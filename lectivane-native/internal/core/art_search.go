package core

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"golang.org/x/image/draw"
)

// Search results are untrusted. Only these short-lived server-side references,
// scoped to the requesting administrator, can be used to preview a picture.
type artResult struct {
	uid, until        int64
	preview, original string
	commonsPage       int64
	panorama          bool
}

type commonsImages struct {
	Pages []struct {
		Title     string
		PageID    int64
		ImageInfo []struct {
			URL, ThumbURL, DescriptionURL, Mime string
			Width, Height                       int
		}
	}
}

func publicArtClient() *http.Client {
	return &http.Client{Timeout: 14 * time.Second, CheckRedirect: noRedirect, Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, target string) (net.Conn, error) {
			// WEB_HOSTS applies to configured downloads, never to search results.
			return dialWebAddress(ctx, network, target, false)
		}, MaxIdleConns: 8, IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 6 * time.Second,
	}}
}

func artURL(s string) bool {
	u, err := webURL(s)
	if err != nil || len(s) > 3000 || u.Scheme != "https" || u.Port() != "" && u.Port() != "443" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if ip, err := netip.ParseAddr(host); err == nil {
		return publicIP(ip)
	}
	return strings.Contains(host, ".") && !strings.HasSuffix(host, ".local") && !strings.HasSuffix(host, ".localhost")
}
func (a *App) searchArt(ctx context.Context, uid int64, b M) (any, error) {
	if a.cfg.Offline {
		return nil, bad("La recherche d’images est désactivée en mode hors ligne.")
	}
	q := limit(b["q"], 180)
	if len([]rune(q)) < 2 {
		return nil, bad("Saisissez un titre ou quelques mots-clés.")
	}
	provider := str(b, "provider")
	var endpoint string
	switch provider {
	case "google":
		key := str(a.config("highlightSearch"), "key")
		if key == "" {
			return nil, bad("Choisissez Openverse ou Wikimedia Commons sans clé, ou ajoutez une clé SerpApi dans Accueil par défaut du serveur → À la une → Source et fonds → Options avancées.")
		}
		endpoint = "https://serpapi.com/search.json?" + url.Values{"engine": {"google_images"}, "q": {q}, "api_key": {key}, "hl": {"fr"}, "gl": {"fr"}, "safe": {"active"}, "tbs": {"isz:l"}}.Encode()
	case "openverse":
		// The API's "wide" and "large" filters exclude usable landscapes.
	case "commons":
		endpoint = "https://commons.wikimedia.org/w/api.php?" + url.Values{
			"action": {"query"}, "format": {"json"}, "formatversion": {"2"}, "generator": {"search"},
			"gsrsearch": {q}, "gsrnamespace": {"6"}, "gsrlimit": {"24"},
			"prop": {"imageinfo"}, "iiprop": {"url|size|mime"}, "iiurlwidth": {"330"},
		}.Encode()
	default:
		return nil, invalid
	}
	var raw struct {
		Error  any
		Images []struct {
			Title, Thumbnail, Original, Link string
			Width                            int `json:"original_width"`
			Height                           int `json:"original_height"`
		} `json:"images_results"`
		Query   commonsImages
		Results []openPicture
	}
	if provider == "openverse" {
		pictures, err := a.openPictures(ctx, q, false)
		if err != nil {
			return nil, err
		}
		raw.Results = pictures
	} else if _, err := a.fetch(ctx, endpoint, nil, nil, &raw); err != nil {
		if provider == "google" {
			return nil, bad("Recherche Google Images indisponible. Vérifiez la clé SerpApi et votre quota.")
		}
		return nil, bad("Wikimedia Commons est indisponible. Réessayez plus tard.")
	}
	if provider == "commons" && raw.Error != nil {
		if strings.Contains(str(obj(raw.Error), "code"), "too-busy") {
			return nil, bad("Wikimedia Commons est temporairement surchargé. Réessayez dans quelques instants.")
		}
		return nil, bad("Wikimedia Commons ne peut pas traiter la recherche. Réessayez plus tard.")
	}
	if raw.Error != nil && !strings.Contains(strings.ToLower(text(raw.Error)), "hasn't returned any results") {
		return nil, bad("La source d’images n’a pas pu traiter la recherche. Vérifiez les mots-clés ou votre quota.")
	}
	items := []M{}
	seen := map[string]bool{}
	add := func(title, page, preview, original string, w, h int, pageID int64) {
		if len(items) >= 12 || seen[original] || !artURL(page) || !artURL(original) || !artURL(preview) || (!panoramic(w, h) && (provider != "openverse" || !landscape(w, h))) {
			return
		}
		seen[original] = true
		token := random()
		a.lock.Lock()
		if len(a.artResults) >= 512 {
			for k := range a.artResults {
				delete(a.artResults, k)
				break
			}
		}
		a.artResults[token] = artResult{uid: uid, until: now() + 10*60000, preview: preview, original: original, commonsPage: pageID}
		a.lock.Unlock()
		u, _ := url.Parse(page)
		items = append(items, M{"token": token, "title": limit(title, 145), "page": page, "source": u.Hostname(), "width": w, "height": h})
	}
	for _, result := range raw.Images {
		if result.Width <= 10000 && result.Height <= 6000 && int64(result.Width)*int64(result.Height) <= 20000000 {
			add(result.Title, result.Link, result.Thumbnail, result.Original, result.Width, result.Height, 0)
		}
	}
	for _, result := range raw.Results {
		if result.Mature || !landscape(result.Width, result.Height) {
			continue
		}
		title := result.Title
		if result.Creator != "" {
			title = limit(result.Creator, 55) + " · " + title
		}
		if result.License != "" {
			title = strings.ToUpper(result.License) + " · " + title
		}
		preview, original := openversePictures(result.Thumbnail, result.URL, result.Width, result.Height)
		add(title, result.Page, preview, original, result.Width, result.Height, 0)
	}
	for _, p := range raw.Query.Pages {
		if len(p.ImageInfo) == 0 {
			continue
		}
		f := p.ImageInfo[0]
		if among(f.Mime, "image/jpeg", "image/png", "image/webp") {
			id := p.PageID
			if f.Width <= 2400 || f.Width > f.Height*5 {
				id = 0
			}
			add(strings.TrimPrefix(p.Title, "File:"), f.DescriptionURL, f.ThumbURL, f.URL, f.Width, f.Height, id)
		}
	}
	return M{"items": items}, nil
}

// Prefer Wikimedia's standard sizes when Openverse points to Commons.
// The external thumbnail service can fail even with a valid original.
func openversePictures(thumb, original string, width, height int) (string, string) {
	const root = "https://upload.wikimedia.org/wikipedia/commons/"
	if !strings.HasPrefix(original, root) || strings.ContainsAny(original, "?#") {
		return thumb, original
	}
	path := strings.TrimPrefix(original, root)
	parts := strings.Split(path, "/")
	if len(parts) != 3 || len(parts[0]) != 1 || len(parts[1]) != 2 || !among(extension(parts[2]), "jpg", "jpeg", "png", "webp") {
		return thumb, original
	}
	base := root + "thumb/" + path + "/"
	if width > 1920 && 1920*height >= 360*width {
		original = base + "1920px-" + parts[2]
	}
	return base + "330px-" + parts[2], original
}

func panoramic(w, h int) bool {
	return w >= 960 && h >= 360 && w <= 30000 && h <= 20000 && w*10 >= h*16
}

// Fetch a screen-sized version on demand, avoiding multi-megabyte originals.
func (a *App) commonsPanorama(ctx context.Context, id int64) string {
	var raw struct{ Query commonsImages }
	endpoint := "https://commons.wikimedia.org/w/api.php?" + url.Values{
		"action": {"query"}, "format": {"json"}, "formatversion": {"2"}, "pageids": {text(id)},
		"prop": {"imageinfo"}, "iiprop": {"url"}, "iiurlwidth": {"1920"},
	}.Encode()
	if _, err := a.fetch(ctx, endpoint, nil, nil, &raw); err == nil {
		for _, p := range raw.Query.Pages {
			if p.PageID == id && len(p.ImageInfo) > 0 && artURL(p.ImageInfo[0].ThumbURL) {
				return p.ImageInfo[0].ThumbURL
			}
		}
	}
	return ""
}

func (a *App) artPreview(ctx context.Context, w http.ResponseWriter, r *http.Request, uid int64) error {
	params := r.URL.Query()
	a.lock.Lock()
	art, ok := a.artResults[params.Get("token")]
	a.lock.Unlock()
	if a.cfg.Offline || !ok || uid != art.uid || now() >= art.until {
		return missing
	}
	full := params.Get("full") == "1"
	img, err := a.downloadArt(ctx, art, full)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(img)
	return nil
}

func (a *App) downloadArt(ctx context.Context, art artResult, full bool) ([]byte, error) {
	uri, limit := art.preview, int64(1<<20)
	if full {
		uri, limit = art.original, 12<<20
	}
	if !artURL(uri) {
		return nil, invalid
	}
	select {
	case a.searchSlots <- struct{}{}:
		defer func() { <-a.searchSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if full && art.commonsPage > 0 {
		uri = first(a.commonsPanorama(ctx, art.commonsPage), uri)
	}
	res, err := httpRequest(ctx, a.artClient, "GET", uri, headers{"Accept": "image/jpeg, image/png, image/webp"}, nil)
	if err != nil {
		return nil, bad("Image inaccessible. Choisissez un autre résultat.")
	}
	defer res.Body.Close()
	data, err := readLimited(res.Body, limit)
	if err != nil {
		return nil, err
	}
	if art.panorama {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || !panoramic(cfg.Width, cfg.Height) {
			return nil, invalid
		}
	}
	return cleanArt(data, full)
}

func landscape(w, h int) bool {
	return w >= 800 && h >= 360 && w <= 10000 && h <= 6000 && w*h <= 20000000 && w*10 >= h*11
}

// Re-encode downloaded images to discard metadata and never serve the
// remote response itself. Validate dimensions before allocating pixels.
func cleanArt(data []byte, full bool) ([]byte, error) {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || !among(kind, "png", "jpeg", "webp") || cfg.Width > 10000 || cfg.Height > 6000 ||
		full && !landscape(cfg.Width, cfg.Height) ||
		!full && cfg.Width*cfg.Height > 1500000 {
		return nil, bad("Image incompatible ou dimensions insuffisantes. Choisissez un autre résultat.")
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, bad("Image illisible.")
	}
	src := im.Bounds()
	width := min(360, cfg.Width)
	if full {
		// Center crop without stretching, leaving room for the editor's focal point.
		h := min(cfg.Height, cfg.Width*10/16)
		src.Min.Y += (cfg.Height - h) / 2
		src.Max.Y = src.Min.Y + h
		width = max(960, min(2400, cfg.Width))
		if width*h/cfg.Width < 360 {
			width = cfg.Width
		}
	}
	if width != cfg.Width || src != im.Bounds() {
		scaled := image.NewRGBA(image.Rect(0, 0, width, width*src.Dy()/cfg.Width))
		draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), im, src, draw.Src, nil)
		im = scaled
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, im, &jpeg.Options{Quality: 89}); err != nil || out.Len() > maxBackground {
		return nil, bad("Image trop volumineuse.")
	}
	return out.Bytes(), nil
}
