package core

import (
	"context"
	"encoding/xml"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

type webResponse struct {
	Status string `xml:"status"`
	Link   string `xml:"link"`
	Files  []struct {
		Name string `xml:"name"`
		ID   string `xml:"ident"`
		Size int64  `xml:"size"`
	} `xml:"file"`
}

func (a *App) webshare(ctx context.Context, c M, method string, params url.Values) (webResponse, error) {
	params.Set("wst", str(c, "key"))
	var res webResponse
	data, _, e := request(ctx, a.client, "https://webshare.cz/api/"+method+"/", nil, params)
	if e != nil {
		return res, e
	}
	if xml.Unmarshal(data, &res) != nil || res.Status != "OK" {
		return res, bad("Webshare a refusé la requête. Vérifiez le jeton et le fichier.")
	}
	return res, nil
}

type rssResponse struct {
	Items []struct {
		Title     string `xml:"title"`
		Link      string `xml:"link"`
		Size      string `xml:"size"`
		Language  string `xml:"language"`
		Enclosure struct {
			Href string `xml:"url,attr"`
			Size string `xml:"length,attr"`
		} `xml:"enclosure"`
		Attrs []struct {
			Name  string `xml:"name,attr"`
			Value string `xml:"value,attr"`
		} `xml:"attr"`
	} `xml:"channel>item"`
}

func (a *App) rss(ctx context.Context, c M, id, q, format string) ([]M, error) {
	endpoint := str(c, "url")
	source, cat := "usenet", "7000,7020,7030"
	if id == "jackett" {
		source = "torrent"
		if !strings.HasSuffix(endpoint, "/torznab") && !strings.HasSuffix(endpoint, "/api") {
			endpoint += "/api/v2.0/indexers/all/results/torznab/api"
		}
	}
	if format == "audio" {
		cat = "3030"
	}
	params := url.Values{"apikey": {str(c, "key")}, "t": {"search"}, "q": {q}, "cat": {cat}, "limit": {"50"}}
	data, _, e := request(ctx, a.client, endpoint+"?"+params.Encode(), nil, nil)
	if e != nil {
		return nil, e
	}
	var feed rssResponse
	if xml.Unmarshal(data, &feed) != nil {
		return nil, bad("Flux de résultats indisponible.")
	}
	rows := []M{}
	for _, it := range feed.Items {
		attrs := map[string]string{}
		categories := []string{}
		for _, at := range it.Attrs {
			attrs[at.Name] = at.Value
			if at.Name == "category" {
				categories = append(categories, at.Value)
			}
		}
		target := first(it.Enclosure.Href, it.Link)
		if source == "torrent" {
			target = first(attrs["magneturl"], target)
		}
		if it.Title == "" || target == "" {
			continue
		}
		if strings.HasPrefix(target, "/") {
			target = sameOrigin(endpoint, target)
		}
		row := M{"title": it.Title, "source": source, "provider": id, "name": str(definitionsByID[id], "name") + " · " + it.Title, "url": target, "language": first(attrs["language"], it.Language), "size": number(first(it.Enclosure.Size, it.Size, attrs["size"])), "categories": categories}
		if source == "torrent" && attrs["seeders"] != "" {
			row["seeds"] = number(attrs["seeders"])
		}
		rows = append(rows, row)
		if len(rows) >= 50 {
			break
		}
	}
	return rows, nil
}

// A change of display policy must not invalidate previously approved transfers.
func prowlarrSignature(c M) string {
	connection := combine(c)
	delete(connection, "distantResults")
	return digest(encoded(connection))
}
func (a *App) indexers(ctx context.Context, c M, q, format string) ([]M, error) {
	cat := "7000"
	if format == "audio" {
		cat = "3030"
	}
	params := url.Values{"query": {q}, "type": {"search"}, "limit": {"50"}, "categories": {cat}}
	var items []M
	if _, e := a.fetch(ctx, str(c, "url")+"/api/v1/search?"+params.Encode(), credentials(c), nil, &items); e != nil {
		return nil, e
	}
	rows := []M{}
	for _, it := range items {
		link := first(str(it, "magnetUrl"), str(it, "downloadUrl"))
		source := str(it, "protocol")
		title := limit(it["title"], 500)
		if link == "" || title == "" || !among(source, "torrent", "usenet") {
			continue
		}
		categories := []string{}
		hints := []string{}
		for _, v := range asList(it["categories"]) {
			categories = append(categories, first(str(obj(v), "id"), text(v)))
			// Books/Comics (7030) is shared by manga and BD. It does not
			// identify the type on its own.
			if name := limit(obj(v)["name"], 100); name != "" && canonical(name) != "books comics" && canonical(name) != "comics" {
				hints = append(hints, name)
			}
		}
		languages := []string{}
		for _, v := range asList(it["languages"]) {
			languages = append(languages, first(str(obj(v), "name"), text(v)))
		}
		name := title
		if idx := limit(it["indexer"], 100); idx != "" {
			name = idx + " · " + title
		}
		rows = append(rows, M{"source": source, "provider": "prowlarr", "prowlarr": prowlarrSignature(c), "name": name, "title": title, "indexer": limit(it["indexer"], 100), "url": link, "seeds": it["seeders"], "size": it["size"], "categories": categories, "language": first(str(obj(it["language"]), "name"), str(it, "language"), strings.Join(languages, ", "))})
		if id := str(it, "infoHash"); source == "torrent" && torrentHashRE.MatchString(id) {
			rows[len(rows)-1]["infoHash"] = strings.ToLower(id)
		}
		if len(hints) > 0 {
			rows[len(rows)-1]["categoryHint"] = limit(strings.Join(hints, " "), 200)
		}
		if len(rows) >= 50 {
			break
		}
	}
	return rows, nil
}
func (a *App) soulseek(ctx context.Context, c M, q, format string) ([]M, error) {
	id := uuid.NewString()
	base := str(c, "url") + "/api/v0/searches"
	h := credentials(c)
	if _, e := a.fetch(ctx, base, h, M{"id": id, "searchText": q, "fileLimit": 300, "searchTimeout": 6000}, nil); e != nil {
		return nil, e
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(4500 * time.Millisecond):
	}
	var responses []M
	if _, e := a.fetch(ctx, base+"/"+id+"/responses", h, nil, &responses); e != nil {
		return nil, e
	}
	rows := []M{}
	for _, r := range responses {
		for _, v := range asList(r["files"]) {
			f := obj(v)
			filename := str(f, "filename")
			if compatible(format, extension(filename)) {
				rows = append(rows, M{"source": "soulseek", "provider": "soulseek", "name": str(r, "username") + " · " + filename, "username": r["username"], "filename": filename, "size": f["size"]})
				if len(rows) == 50 {
					return rows, nil
				}
			}
		}
	}
	return rows, nil
}
func (a downloadScope) releases(ctx context.Context, b M, q, format, lang string, rules M, prowlarrOnly bool, terms []string) ([]M, []string) {
	if !a.active {
		return []M{}, nil
	}
	if a.manager > 0 {
		prowlarrOnly = true
		rules = combine(rules, M{"usenet": "deny"})
	}
	jobs := map[string]func() ([]M, error){}
	if a.on("prowlarr") && (rules["torrent"] != "deny" || rules["usenet"] != "deny") {
		c := a.config("prowlarr")
		jobs["prowlarr"] = func() ([]M, error) { return a.searchIndexers(ctx, c, b, q, format, lang, rules, terms) }
	}
	if prowlarrOnly {
		rows, errs := a.collect(ctx, jobs)
		if a.manager > 0 {
			for _, row := range rows {
				row["binding"] = a.key()
			}
		}
		return rows, errs
	}
	for _, id := range []string{"jackett", "newznab", "soulseek", "webshare"} {
		source := map[string]string{"jackett": "torrent", "newznab": "usenet"}[id]
		if rules[first(source, id)] == "deny" || !a.on(id) {
			continue
		}
		c := a.config(id)
		jobs[id] = func() ([]M, error) {
			switch id {
			case "soulseek":
				return a.soulseek(ctx, c, q, format)
			case "webshare":
				res, err := a.webshare(ctx, c, "search", url.Values{"what": {q}, "limit": {"40"}})
				if err != nil {
					return nil, err
				}
				rows := []M{}
				for _, f := range res.Files {
					if compatible(format, extension(f.Name)) {
						rows = append(rows, M{"source": id, "provider": id, "name": f.Name, "ident": f.ID, "size": f.Size, "ext": extension(f.Name)})
					}
				}
				return rows, nil
			default:
				return a.rss(ctx, c, id, q, format)
			}
		}
	}
	direct := []M{}
	id := "gutenberg"
	if format == "audio" {
		id = "librivox"
	}
	if rules["web"] != "deny" && a.on(id) {
		for _, r := range append([]M{obj(b["release"])}, defs.Editions[str(b, "id")]...) {
			if r["format"] == format && (lang == "any" || code(r["language"]) == lang) {
				direct = append(direct, combine(r, M{"provider": id, "known": true}))
			}
		}
		if (len(direct) == 0 || q != str(b, "title")) && !a.cfg.Offline {
			jobs[id] = func() ([]M, error) {
				books, e := a.metadata(ctx, id, nil, q, lang)
				if e != nil {
					return nil, e
				}
				rows := []M{}
				for _, v := range books {
					if r := obj(v["release"]); len(r) > 0 {
						rows = append(rows, combine(r, M{"provider": id, "title": v["title"], "author": v["author"], "book": v}))
					}
				}
				return rows, nil
			}
		}
	}
	rows, problems := a.collect(ctx, jobs)
	return append(direct, rows...), problems
}

var magnet = regexp.MustCompile(`(?i)^magnet:\?xt=urn:bt(?:ih|mh):`)

func (a downloadScope) parseOptions(data M, proposal bool) (M, error) {
	source := str(data, "source")
	if defs.SourceNames[source] == nil {
		return nil, bad("Source inconnue.")
	}
	if source != "web" && !a.on(source) && (!proposal || !among(source, "torrent", "usenet")) {
		return nil, bad("Activez le client " + str(defs.SourceNames, source) + ".")
	}
	opts := M{"source": source, "chosenLabel": limit(first(str(data, "chosenLabel"), str(data, "name")), 360)}
	if title := limit(first(str(data, "releaseTitle"), str(data, "title")), 500); title != "" {
		opts["releaseTitle"] = title
	}
	if id := str(data, "infoHash"); source == "torrent" && torrentHashRE.MatchString(id) {
		opts["infoHash"] = strings.ToLower(id)
	}
	if hint := limit(data["categoryHint"], 200); hint != "" {
		opts["categoryHint"] = hint
	}
	if sig := str(data, "prowlarr"); sig != "" {
		if !a.on("prowlarr") || prowlarrSignature(a.config("prowlarr")) != sig {
			return nil, conflict("La connexion Prowlarr a changé. Relancez la recherche.")
		}
		opts["prowlarr"] = sig
	}
	switch source {
	case "irc":
		pack := strings.TrimPrefix(str(data, "pack"), "#")
		if len(pack) > 9 || !numeric.MatchString(pack) {
			return nil, bad("Numéro de pack invalide.")
		}
		opts["pack"] = pack
	case "soulseek":
		user := limit(data["username"], 200)
		if among(user, "", ".", "..") || limit(data["filename"], 1000) == "" || number(data["size"]) <= 0 {
			return nil, invalid
		}
		opts["username"] = user
		opts["filename"] = limit(data["filename"], 1000)
		opts["size"] = number(data["size"])
	case "webshare":
		if !komgaKey.MatchString(str(data, "ident")) {
			return nil, invalid
		}
		opts["ident"] = data["ident"]
		opts["ext"] = limit(data["ext"], 8)
		opts["name"] = limit(data["name"], 500)
	default:
		link := str(data, "url")
		if len(link) > 8192 {
			return nil, invalid
		}
		if source != "torrent" || !magnet.MatchString(link) {
			if _, e := webURL(link); e != nil {
				return nil, e
			}
		}
		opts["url"] = link
		opts["ext"] = limit(data["ext"], 8)
	}
	return opts, nil
}
