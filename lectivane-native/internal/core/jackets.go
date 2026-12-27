package core

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/image/draw"
)

func validISBN(id string) bool {
	if len(id) != 13 || isbn(id) != id {
		return false
	}
	sum := 0
	for i, r := range id {
		sum += int(r-'0') * (1 + 2*(i%2))
	}
	return sum%10 == 0
}

func jacketISBN(b M, f string) string {
	if !among(f, "book", "audio") {
		return ""
	}
	formats := stringsOf(b["formats"])
	found := false
	for _, k := range formats {
		if f == k {
			found = true
		}
	}
	if !found {
		return ""
	}
	_, _, id := identifiedTitle(b, f)
	if validISBN(id) {
		return id
	}
	return ""
}

func (a *App) jacket(ctx context.Context, w http.ResponseWriter, r *http.Request, u user) error {
	id, format := r.URL.Query().Get("id"), r.URL.Query().Get("format")
	prefix, _, _ := strings.Cut(id, ":")
	if len(id) > 350 || id == "" || (prefix != "deposit" && !libraryID(prefix) && synopsisIDs[prefix] == "") {
		return missing
	}
	if prefix == "deposit" {
		if u.ID == 0 {
			return missing
		}
		if _, e := a.one(ctx, "SELECT 1 FROM library WHERE origin='local' AND book_id=? AND format=?", id, format); e != nil {
			return missing
		}
	} else if libraryID(prefix) {
		if u.ID == 0 || !a.on(prefix) {
			return missing
		}
		if _, e := a.one(ctx, "SELECT 1 FROM library WHERE origin=? AND book_id=? AND format=?", prefix, id, format); e != nil {
			return missing
		}
	} else if !a.on(synopsisIDs[prefix]) || u.ID == 0 && among(prefix, "hc", "hce", "hcs", "gb") {
		return missing
	}
	b, e := a.book(ctx, id)
	if e != nil {
		return missing
	}
	n := jacketISBN(b, format)
	if u.ID != 0 && n != r.URL.Query().Get("isbn") {
		// The provider ID is stable across a correction. Only a saved ISBN
		// of a copy still in this library can authorize a different cover.
		origin := "local"
		if libraryID(prefix) {
			origin = prefix
		}
		var raw, revision string
		if a.db.QueryRowContext(ctx, `SELECT data,revision FROM library_editions JOIN library USING(origin,book_id,format)
			WHERE origin=? AND book_id=? AND format=?`, origin, id, format).Scan(&raw, &revision) == nil {
			applyEdition(b, decode(raw), format, revision)
			n = jacketISBN(b, format)
		}
	}
	if n == "" || n != r.URL.Query().Get("isbn") {
		return missing
	}
	ctx, cancel := context.WithTimeout(ctx, 16*time.Second)
	defer cancel()
	unlock, err := a.lockJacket(ctx, n+format)
	if err != nil {
		return missing
	}
	defer unlock()
	select {
	case a.jacketSlots <- struct{}{}:
		defer func() { <-a.jacketSlots }()
	case <-ctx.Done():
		return missing
	}
	data := a.jacketData(ctx, b, n, format, u.ID != 0)
	if len(data) == 0 {
		return missing
	}
	return serveJacket(w, r, data)
}

// Never substitute a cover using the title, a series, or the work's default
// edition. Cache only the verified edition in the requested medium.
func (a *App) jacketData(ctx context.Context, b M, n, f string, signedIn bool) []byte {
	if !validISBN(n) || n != jacketISBN(b, f) {
		return nil
	}
	key := "isbn:" + n + ":" + f
	epoch := a.thumbs.epoch.Load()
	if source, picture, ok := a.thumbs.get(ctx, key); ok {
		if source == "" && signedIn {
			return nil
		}
		if source != "" && a.on(source) && (signedIn || !among(source, "hardcover", "google")) {
			return picture
		}
	}
	if a.cfg.Offline {
		return nil
	}
	try := func(provider, uri string) []byte {
		if uri == "" || ctx.Err() != nil || !a.on(provider) || !signedIn && among(provider, "hardcover", "google") {
			return nil
		}
		pic, until := a.jacketJPEG(ctx, provider, uri)
		if len(pic) > 0 {
			_ = a.thumbs.put(ctx, key, provider, pic, until, epoch)
		}
		return pic
	}
	rows, _ := a.query(ctx, "SELECT data FROM books WHERE isbn=? AND id<>? AND json_extract(data,'$.cover') IS NOT NULL LIMIT 10", n, b["id"])
	for _, r := range rows {
		other := decode(r["data"])
		prefix, _, _ := strings.Cut(str(other, "id"), ":")
		p := synopsisIDs[prefix]
		if p != "" && p != "openlibrary" && jacketISBN(other, f) == n {
			if pic := try(p, str(other, "cover")); pic != nil {
				return pic
			}
		}
	}
	if f == "book" && a.on("bnf") {
		if strings.Contains(canonical(str(b, "publisher")), "michel lafon") {
			if pic := try("bnf", a.lafonArt(ctx, n)); pic != nil {
				return pic
			}
		}
		params := url.Values{"EAN": {n}, "couverture": {"1"}, "taille": {"originale"}, "largeur": {"500"}, "hauteur": {"750"}}
		if pic := try("bnf", "https://openapi.bnf.fr/couverture/image/image/recupererImage?"+params.Encode()); pic != nil {
			return pic
		}
	}
	if f == "book" && signedIn && a.on("hardcover") {
		h := headers{"Authorization": "Bearer " + strings.TrimSpace(strings.TrimPrefix(str(a.config("hardcover"), "key"), "Bearer "))}
		var result M
		payload := M{"query": `query Cover($isbn:String!){editions(limit:3,where:{isbn_13:{_eq:$isbn}}){isbn_13 image{url}}}`, "variables": M{"isbn": n}}
		if _, err := a.fetch(ctx, "https://api.hardcover.app/v1/graphql", h, payload, &result); err == nil {
			for _, v := range asList(obj(result["data"])["editions"]) {
				row := obj(v)
				if isbn(str(row, "isbn_13")) == n {
					if pic := try("hardcover", str(obj(row["image"]), "url")); pic != nil {
						return pic
					}
				}
			}
		}
	}
	if f == "book" && signedIn && a.on("google") {
		list, _ := a.metadata(ctx, "google", a.config("google"), n, "any")
		for _, row := range list {
			if jacketISBN(row, f) == n {
				if pic := try("google", str(row, "cover")); pic != nil {
					return pic
				}
			}
		}
	}
	if f == "book" && a.on("openlibrary") {
		if pic := try("openlibrary", "https://covers.openlibrary.org/b/isbn/"+n+"-L.jpg?default=false"); pic != nil {
			return pic
		}
	}
	if a.on("applebooks") {
		lang := first(code(b["language"]), "any")
		list, _ := a.appleSearch(ctx, n, lang, f)
		for _, row := range list {
			if jacketISBN(row, f) == n {
				if pic := try("applebooks", str(row, "cover")); pic != nil {
					return pic
				}
			}
		}
	}
	if signedIn && ctx.Err() == nil {
		_ = a.thumbs.put(ctx, key, "", nil, now()+6*3600000, epoch)
	}
	return nil
}

var lafonURL = regexp.MustCompile(`<loc>(https://www\.michel-lafon\.fr/books/[a-zA-Z0-9_-]+-([0-9]{8}))</loc>`)
var lafonCover = regexp.MustCompile(`<meta content="(https://cdn\.prod\.website-files\.com/[^"]+)" property="og:image"`)

func (a *App) lafonArt(ctx context.Context, n string) string {
	if !validISBN(n) {
		return ""
	}
	manifest, _, err := request(ctx, a.artClient, "https://www.michel-lafon.fr/sitemap.xml", nil, nil)
	if err != nil {
		return ""
	}
	for _, v := range lafonURL.FindAllSubmatch(manifest, -1) {
		if string(v[2]) != n[5:] {
			continue
		}
		page, _, err := request(ctx, a.artClient, string(v[1]), nil, nil)
		if err != nil || !bytes.Contains(page, []byte(">"+n+"<")) {
			continue
		}
		m := lafonCover.FindSubmatch(page)
		if len(m) == 2 && bytes.Contains(m[1], []byte("_"+n+"WEB.")) {
			return string(m[1])
		}
	}
	return ""
}

func allowedCover(p, src string) bool {
	if !artURL(src) {
		return false
	}
	u, _ := url.Parse(src)
	host := strings.ToLower(u.Hostname())
	return p == "bnf" && among(host, "openapi.bnf.fr", "cdn.prod.website-files.com") ||
		p == "applebooks" && strings.HasSuffix(host, ".mzstatic.com") ||
		p == "hardcover" && host == "assets.hardcover.app" ||
		p == "google" && among(host, "books.google.com", "books.google.fr", "books.googleusercontent.com") ||
		p == "openlibrary" && host == "covers.openlibrary.org" ||
		p == "mangadex" && host == "uploads.mangadex.org" || p == "anilist" && among(host, "s4.anilist.co", "s.anilist.co") ||
		p == "jikan" && host == "cdn.myanimelist.net" || p == "comicvine" && among(host, "comicvine.gamespot.com", "comicvine1.cbsistatic.com") ||
		p == "gutenberg" && among(host, "gutenberg.org", "www.gutenberg.org") || p == "librivox" && (among(host, "librivox.org", "archive.org") || strings.HasSuffix(host, ".archive.org"))
}
func (a *App) jacketJPEG(ctx context.Context, p, src string) ([]byte, int64) {
	if !allowedCover(p, src) {
		return nil, 0
	}
	job, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := httpRequest(job, a.artClient, "GET", src, headers{"Accept": "image/jpeg,image/png,image/webp"}, nil)
	if err != nil {
		return nil, 0
	}
	defer res.Body.Close()
	data, err := readLimited(res.Body, 5<<20)
	if err != nil {
		return nil, 0
	}
	return jacketThumbnail(data), coverDeadline(res.Header)
}

func jacketThumbnail(data []byte) []byte {
	cfg, typ, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || !among(typ, "jpeg", "png", "webp") || cfg.Width < 70 || cfg.Height < 90 || cfg.Width > 6000 || cfg.Height > 7000 || cfg.Width*cfg.Height > 16000000 || cfg.Width > cfg.Height*13/10 {
		return nil
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	if cfg.Width > 540 {
		dest := image.NewRGBA(image.Rect(0, 0, 540, cfg.Height*540/cfg.Width))
		draw.ApproxBiLinear.Scale(dest, dest.Bounds(), im, im.Bounds(), draw.Src, nil)
		im = dest
	}
	var buf bytes.Buffer
	if jpeg.Encode(&buf, im, &jpeg.Options{Quality: 90}) != nil || buf.Len() > 1<<20 {
		return nil
	}
	return buf.Bytes()
}
