package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Only the stable identity and login are needed. Never cache the provider's
// user records, permissions, session cookies or administrative credentials.
type directoryReader struct {
	subject, login string
	inactive       bool
}

func (a *App) webLogin(ctx context.Context, provider, base string, payload M) (string, headers, error) {
	endpoint := base + "/api/v1"
	route := "/auth/login"
	if provider == "kavita" {
		endpoint, route = base+"/api", "/Account/login"
	}
	var response M
	_, err := a.fetch(ctx, endpoint+route, nil, payload, &response)
	if provider == "bookorbit" && (safeError(err) == "HTTP 404" || safeError(err) == "HTTP 405") {
		// Earlier BookOrbit servers used an unversioned API.
		endpoint = base + "/api"
		_, err = a.fetch(ctx, endpoint+route, nil, payload, &response)
	}
	if err != nil {
		return "", nil, err
	}
	token := first(str(response, "accessToken"), str(obj(response["data"]), "accessToken"))
	if provider == "kavita" {
		token = str(response, "token")
	}
	if token == "" || yes(response["requires2FA"]) || yes(response["requiresTwoFactor"]) {
		return "", nil, bad("Connexion Web incomplète. Utilisez un compte autorisé à consulter les utilisateurs via l’API.")
	}
	return endpoint, headers{"Authorization": "Bearer " + token}, nil
}

func readDirectoryPage(ctx context.Context, cl *http.Client, uri string, auth headers) ([]M, int, error) {
	res, err := httpRequest(ctx, cl, http.MethodGet, uri, auth, nil)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	data, err := readLimited(res.Body, 12<<20)
	if err != nil {
		return nil, 0, err
	}
	// UseNumber preserves large subject IDs without a float round trip.
	var payload any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if !json.Valid(data) || dec.Decode(&payload) != nil {
		return nil, 0, bad("Le serveur n’a pas renvoyé de liste d’utilisateurs. Vérifiez la version et les droits du compte Web.")
	}
	total := -1
	if envelope, ok := payload.(map[string]any); ok {
		if v, ok := envelope["total"]; ok {
			total = int(number(v))
		}
		payload = nil
		for _, key := range []string{"users", "rows", "content", "items", "data"} {
			if rows, ok := envelope[key].([]any); ok {
				payload = rows
				break
			}
		}
	}
	items, ok := payload.([]any)
	if !ok {
		return nil, 0, bad("La liste d’utilisateurs de ce serveur est dans un format inconnu.")
	}
	rows := make([]M, 0, len(items))
	for _, v := range items {
		rows = append(rows, obj(v))
	}
	return rows, total, nil
}

func directoryEntry(provider string, row M) (directoryReader, bool) {
	login := first(str(row, "username"), str(row, "userName"))
	switch provider {
	case "jellyfin":
		login = str(row, "Name")
		row = M{"id": jellyKey(str(row, "Id")), "disabled": obj(row["Policy"])["IsDisabled"]}
	case "komga":
		login = str(row, "email")
	case "calibre":
		login = str(row, "name")
	}
	r := directoryReader{subject: str(row, "id"), login: strings.TrimSpace(login)}
	if !subjectPattern.MatchString(r.subject) || r.subject == "0" || r.login == "" || len(r.login) > 254 || strings.IndexFunc(r.login, unicode.IsControl) != -1 {
		return directoryReader{}, false
	}
	r.inactive = yes(row["isLocked"]) || yes(row["disabled"]) || yes(row["isDisabled"]) || yes(row["isPending"]) || row["enabled"] == false || row["active"] == false || row["isActive"] == false
	return r, true
}

// The server is always read from the enabled library connection. A separate
// Web account supplied by the administrator is used only for this preview.
func (a *App) directory(ctx context.Context, id, base, name, password string) ([]directoryReader, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	client := a.client
	creds := M{"username": name, "password": password}
	var auth headers
	var uri string
	switch id {
	case "audiobookshelf":
		p, h, e := a.audioWebLogin(ctx, base, name, password)
		if e != nil {
			return nil, 0, e
		}
		if !among(str(p, "type"), "root", "admin") {
			return nil, 0, forbidden
		}
		auth, uri = h, base+"/api/users"
	case "jellyfin":
		s, e := a.jellyLogin(ctx, base, name, password, random())
		if e != nil {
			return nil, 0, e
		}
		defer a.jellyLogout(base, s)
		if !s.admin {
			return nil, 0, forbidden
		}
		auth, uri = s.headers(), base+"/Users"
	case "grimmory", "bookorbit", "kavita":
		endpoint, h, err := a.webLogin(ctx, id, base, creds)
		if err != nil {
			return nil, 0, err
		}
		auth = h
		uri = endpoint + "/users"
		if id == "kavita" {
			uri += "?includePending=false"
		}
	case "komga":
		if strings.Contains(name, ":") {
			return nil, 0, invalid
		}
		auth, uri = credentials(creds), base+"/api/v2/users"
	case "calibre":
		cl, err := a.calibreSession(ctx, combine(creds, M{"url": base}))
		if err != nil {
			return nil, 0, err
		}
		client, uri = cl, base+"/ajax/listusers"
	default:
		return nil, 0, forbidden
	}
	var readers []directoryReader
	seen := map[string]bool{}
	skipped, offset := 0, 0
	for page := 0; ; page++ {
		address := uri
		switch id {
		case "bookorbit":
			address += fmt.Sprintf("?page=%d&pageSize=100", page)
		case "calibre":
			address += fmt.Sprintf("?offset=%d&limit=100&sort=id&order=asc", offset)
		}
		rows, total, err := readDirectoryPage(ctx, client, address, auth)
		if err != nil {
			return nil, 0, err
		}
		offset += len(rows)
		if total > 5000 || offset > 5000 {
			return nil, 0, bad("La liste dépasse 5 000 utilisateurs. Aucun compte n’a été importé.")
		}
		before := len(readers)
		for _, entry := range rows {
			r, ok := directoryEntry(id, entry)
			if !ok || seen[r.subject] {
				skipped++
				continue
			}
			readers = append(readers, r)
			seen[r.subject] = true
		}
		if offset >= total {
			break
		}
		if !among(id, "calibre", "bookorbit") || len(rows) == 0 || len(readers) == before || page >= 99 {
			return nil, 0, bad("Liste incomplète. Relancez la lecture des utilisateurs.")
		}
	}
	slices.SortStableFunc(readers, func(a, b directoryReader) int {
		return strings.Compare(strings.ToLower(a.login), strings.ToLower(b.login))
	})
	return readers, skipped, nil
}
