package core

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

func (a *App) importAuth(ctx context.Context, id string, c M) (headers, error) {
	if id == "bookorbit" {
		return headers{"X-Api-Key": str(c, "password")}, nil
	}
	var data M
	if _, e := a.fetch(ctx, str(c, "url")+"/api/v1/auth/login", nil, M{"username": c["username"], "password": c["password"]}, &data); e != nil {
		if id == "grimmory" && safeError(e) == "HTTP 404" {
			return nil, bad("Connexion à Grimmory introuvable (HTTP 404). Vérifiez l’adresse d’import et le relais web.")
		}
		return nil, e
	}
	jwt := first(str(data, "accessToken"), str(obj(data["data"]), "accessToken"))
	if jwt == "" {
		return nil, bad("Connexion Grimmory refusée. Utilisez un compte local autorisé.")
	}
	return headers{"Authorization": "Bearer " + jwt}, nil
}

// The setting is per server, not per library. Decode the one public number
// we need, and never cache or expose other application settings. Older
// versions and restricted accounts may not expose it at all.
func (a *App) grimmoryUploadLimit(ctx context.Context, base string, h headers) int64 {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	var settings struct {
		Limit int64 `json:"maxFileUploadSizeInMb"`
		Data  struct {
			Limit int64 `json:"maxFileUploadSizeInMb"`
		} `json:"data"`
	}
	if _, e := a.fetch(ctx, base+"/api/v1/settings", h, nil, &settings); e != nil {
		return 0
	}
	if settings.Limit == 0 {
		settings.Limit = settings.Data.Limit
	}
	if settings.Limit <= 0 || settings.Limit > 1<<40 {
		return 0
	}
	return settings.Limit
}

func (a *App) testDestination(ctx context.Context, id string, c M) (any, error) {
	if id == "calibre" {
		_, _, e := a.calibre(ctx, c)
		return M{"message": "Formulaire d’envoi de Calibre-Web accessible."}, e
	}
	h, e := a.importAuth(ctx, id, c)
	if e != nil {
		return nil, e
	}
	var res any
	responseHeaders, e := a.fetch(ctx, str(c, "url")+"/api/v1/libraries", h, nil, &res)
	if e != nil {
		return nil, e
	}
	if obj(res)["data"] != nil {
		res = obj(res)["data"]
	}
	paths := []M{}
	for _, v := range asList(res) {
		row := obj(v)
		if !numeric.MatchString(str(row, "id")) {
			continue
		}
		var folders []any
		for _, k := range []string{"paths", "libraryPaths", "folders"} {
			if list := asList(row[k]); len(list) > 0 {
				folders = list
				break
			}
		}
		if id == "bookorbit" && len(folders) == 0 {
			paths = append(paths, M{"libraryId": row["id"], "pathId": "", "label": str(row, "name") + " · Dossier par défaut"})
		}
		for _, f := range folders {
			d := obj(f)
			if numeric.MatchString(str(d, "id")) {
				paths = append(paths, M{"libraryId": row["id"], "pathId": d["id"], "label": str(row, "name") + " · " + first(str(d, "path"), str(d, "folderPath"), str(d, "name"), "Dossier "+str(d, "id"))})
			}
		}
	}
	message := "Connexion réussie."
	if len(paths) == 0 {
		message = "Aucun dossier accessible. Vérifiez les bibliothèques et les droits d’ajout du compte."
	}
	if id == "grimmory" {
		if mb := a.grimmoryUploadLimit(ctx, str(c, "url"), h); mb > 0 {
			message += " Limite de Grimmory par fichier · " + text(mb) + " Mio."
		}
	}
	result := M{"paths": paths, "message": message}
	if id == "grimmory" && responseHeaders.Get("Cf-Ray") != "" {
		result["advice"] = "La connexion passe par Cloudflare, qui peut limiter la taille des fichiers. Pour les gros PDF, privilégiez l’adresse directe de Grimmory sur votre réseau."
	}
	return result, nil
}

var csrfInput = regexp.MustCompile(`(?i)<input\b[^>]*\bname=["']csrf_token["'][^>]*>`)
var csrfValue = regexp.MustCompile(`(?i)\bvalue=["']([^"']+)["']`)
var uploadForm = regexp.MustCompile(`(?is)<form\b[^>]*\bid=["']form-upload["'][^>]*>.*?</form>`)
var calibreLink = regexp.MustCompile(`/book/([1-9]\d*)/?(?:[?#].*)?$`)

func csrf(data []byte) string {
	tag := csrfInput.Find(data)
	if matches := csrfValue.FindSubmatch(tag); len(matches) > 0 {
		return html.UnescapeString(string(matches[1]))
	}
	return ""
}
func (a *App) calibreSession(ctx context.Context, c M) (*http.Client, error) {
	jar, _ := cookiejar.New(nil)
	cl := &http.Client{Timeout: 24 * time.Second, Jar: jar, CheckRedirect: noRedirect, Transport: a.client.Transport}
	base := str(c, "url")
	login, _, e := request(ctx, cl, base+"/login", nil, nil)
	if e != nil {
		return nil, e
	}
	form := url.Values{"username": {str(c, "username")}, "password": {str(c, "password")}, "csrf_token": {csrf(login)}}
	req, e := http.NewRequestWithContext(ctx, "POST", base+"/login", strings.NewReader(form.Encode()))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// Flask-Login binds this session to the user agent used at sign-in.
	req.Header.Set("User-Agent", httpUserAgent())
	req.Header.Set("Referer", base+"/login")
	res, e := cl.Do(req)
	if e != nil {
		return nil, e
	}
	_ = res.Body.Close()
	if res.StatusCode != 302 && res.StatusCode != 303 {
		return nil, bad("Connexion Calibre-Web refusée. Vérifiez le compte local.")
	}
	return cl, nil
}
func (a *App) calibre(ctx context.Context, c M) (*http.Client, string, error) {
	base := str(c, "url")
	cl, e := a.calibreSession(ctx, c)
	if e != nil {
		return nil, "", e
	}
	page, _, e := request(ctx, cl, base+"/", nil, nil)
	if e != nil {
		return nil, "", e
	}
	upload := uploadForm.Find(page)
	if !bytes.Contains(upload, []byte("btn-upload")) {
		return nil, "", bad("Activez les envois dans Calibre-Web et autorisez le compte à ajouter des livres.")
	}
	return cl, csrf(upload), nil
}
func (a *App) upload(ctx context.Context, id string, c M, file *os.File, name string) (string, error) {
	cl := &http.Client{Timeout: 30 * time.Minute, Transport: a.client.Transport, CheckRedirect: noRedirect}
	base := str(c, "url")
	endpoint := base + "/api/v1/"
	field := "file"
	h := headers{}
	pre := new(bytes.Buffer)
	body := multipart.NewWriter(pre)
	var e error
	if id == "calibre" {
		session, token, err := a.calibre(ctx, c)
		if err != nil {
			return "", err
		}
		cl.Jar = session.Jar
		h["Referer"] = base + "/"
		field = "btn-upload"
		endpoint = base + "/upload"
		if e = body.WriteField("csrf_token", token); e != nil {
			return "", e
		}
	} else {
		h, e = a.importAuth(ctx, id, c)
		if e != nil {
			return "", e
		}
		switch id {
		case "grimmory":
			endpoint += "files/upload?libraryId=" + str(c, "libraryId") + "&pathId=" + str(c, "pathId")
		case "bookorbit":
			endpoint += "libraries/" + str(c, "libraryId") + "/upload"
			if str(c, "pathId") != "" {
				endpoint += "?folderId=" + str(c, "pathId")
			}
		default:
			return "", invalid
		}
	}
	if _, e = body.CreateFormFile(field, name); e != nil {
		return "", e
	}
	split := pre.Len()
	if e = body.Close(); e != nil {
		return "", e
	}
	h["Content-Type"] = body.FormDataContentType()
	payload := io.MultiReader(bytes.NewReader(pre.Bytes()[:split]), file, bytes.NewReader(pre.Bytes()[split:]))
	req, e := http.NewRequestWithContext(ctx, "POST", endpoint, payload)
	if e != nil {
		return "", e
	}
	info, e := file.Stat()
	if e != nil {
		return "", e
	}
	req.ContentLength = info.Size() + int64(pre.Len())
	if id == "grimmory" {
		if mb := a.grimmoryUploadLimit(ctx, base, headers{"Authorization": h["Authorization"]}); mb > 0 && info.Size() > mb<<20 {
			size := strings.ReplaceAll(fmt.Sprintf("%.1f", float64(info.Size())/(1<<20)), ".", ",")
			return "", bad("Fichier de " + size + " Mio non envoyé. Grimmory accepte jusqu’à " + text(mb) + " Mio par fichier. Dans Grimmory, ouvrez Paramètres → Application → Gestion des fichiers.")
		}
	}
	// Give the server a chance to reject a large request by its headers alone.
	// Keep the real multipart length and send the original file exactly once.
	if id == "grimmory" && info.Size() >= 1<<20 {
		req.Header.Set("Expect", "100-continue")
	}
	for k, v := range h {
		req.Header.Set(k, v)
	}
	req.Header.Set("User-Agent", httpUserAgent())
	res, e := cl.Do(req)
	if e != nil {
		return "", e
	}
	defer res.Body.Close()
	if id == "grimmory" {
		switch res.StatusCode {
		case http.StatusRequestEntityTooLarge:
			relay := "Vérifiez la limite de Grimmory et du relais web."
			if res.Header.Get("Cf-Ray") != "" {
				relay = "La connexion passe par Cloudflare. Vérifiez aussi la limite de Grimmory."
			}
			size := strings.ReplaceAll(fmt.Sprintf("%.1f", float64(info.Size())/(1<<20)), ".", ",")
			return "", bad("Fichier de " + size + " Mio refusé pour sa taille (HTTP 413). " + relay + " Pour les gros fichiers, utilisez l’adresse directe du serveur ou un dossier partagé.")
		case http.StatusNotFound:
			return "", bad("Envoi refusé (HTTP 404). Vérifiez l’adresse d’import et rechargez les bibliothèques de Grimmory.")
		}
	}
	data, e := readLimited(res.Body, 100000)
	if e != nil {
		return "", e
	}
	result := decode(data)
	switch id {
	case "grimmory":
		if res.StatusCode == 204 {
			return "", nil
		}
	case "bookorbit":
		if res.StatusCode == 201 && numeric.MatchString(first(str(result, "bookId"), str(obj(result["data"]), "bookId"))) {
			return "", nil
		}
	case "calibre":
		if match := calibreLink.FindStringSubmatch(sameOrigin(base, str(result, "location"))); res.StatusCode/100 == 2 && match != nil {
			return match[1], nil
		}
	}
	return "", bad("Ajout non confirmé par " + str(definitionsByID[id], "name") + " (HTTP " + text(res.StatusCode) + "). Vérifiez la bibliothèque avant de réessayer.")
}
