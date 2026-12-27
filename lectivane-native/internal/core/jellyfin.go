package core

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// A catalogue account is scoped by Jellyfin. Server-wide API keys have no
// equivalent user policy and must not be used to discover personal libraries.
var jellyID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func jellyKey(s string) string {
	id := strings.ToLower(strings.ReplaceAll(s, "-", ""))
	if !jellyID.MatchString(id) || id == "00000000000000000000000000000000" {
		return ""
	}
	return id
}

type jellySession struct {
	id, name, device, token string
	admin, download         bool
}

func (s jellySession) headers() headers {
	v := `MediaBrowser Client="Lectivane", Device="Lectivane", DeviceId="` + s.device + `", Version="1.3.0"`
	if s.token != "" {
		v += `, Token="` + s.token + `"`
	}
	return headers{"Authorization": v}
}
func (a *App) jellyLogin(ctx context.Context, base, name, password, device string) (jellySession, error) {
	s := jellySession{device: device}
	var data struct {
		AccessToken string
		User        struct {
			ID, Name string
			Policy   struct{ IsDisabled, IsAdministrator, EnableContentDownloading bool }
		}
	}
	if _, e := a.fetch(ctx, base+"/Users/AuthenticateByName", s.headers(), M{"Username": name, "Pw": password}, &data); e != nil {
		return s, e
	}
	u := data.User
	if !subjectPattern.MatchString(data.AccessToken) || u.Policy.IsDisabled || jellyKey(u.ID) == "" || !strings.EqualFold(name, u.Name) {
		return s, unauthorized
	}
	s.id, s.name, s.token, s.admin, s.download = jellyKey(u.ID), u.Name, data.AccessToken, u.Policy.IsAdministrator, u.Policy.EnableContentDownloading
	return s, nil
}
func (a *App) jellyLogout(base string, s jellySession) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = a.fetch(ctx, base+"/Sessions/Logout", s.headers(), M{}, nil)
}

// Coalesce simultaneous cover requests. Credentials are bound to one base and
// one account. A fresh process authenticates again with the same device ID.
type jellyCache struct {
	mu      sync.Mutex
	key     string
	session jellySession
	until   time.Time
}

func (a *App) jellyAccount(ctx context.Context, c M) (jellySession, error) {
	base, name := str(c, "url"), str(c, "username")
	if name == "" || str(c, "password") == "" {
		return jellySession{}, bad("Utilisez un compte Jellyfin dédié au catalogue.")
	}
	device := digest("lectivane:" + base + ":" + name)
	key := digest(device + ":" + str(c, "password"))
	slot := &a.jelly[(int(device[0])*31+int(device[1]))%len(a.jelly)]
	slot.mu.Lock()
	defer slot.mu.Unlock()
	if slot.key == key && time.Now().Before(slot.until) {
		return slot.session, nil
	}
	s, e := a.jellyLogin(ctx, base, name, str(c, "password"), device)
	if e == nil {
		slot.key, slot.session, slot.until = key, s, time.Now().Add(10*time.Minute)
	}
	return s, e
}
func (a *App) assetHeaders(ctx context.Context, c M, download bool) (headers, error) {
	switch str(c, "assetAuth") {
	case "jellyfin":
		s, e := a.jellyAccount(ctx, c)
		if e != nil {
			return nil, e
		}
		if download && !s.download {
			return nil, forbidden
		}
		return s.headers(), nil
	case "audiobookshelf":
		h := audioHeaders(c)
		if download {
			var me M
			if _, err := a.fetch(ctx, str(c, "url")+"/api/me", h, nil, &me); err != nil {
				return nil, err
			}
			if !yes(obj(me["permissions"])["download"]) || yes(me["isLocked"]) || me["isActive"] == false {
				return nil, forbidden
			}
		}
		return h, nil
	}
	return credentials(c), nil
}

type jellyItem struct {
	ID, Name, Type, Container, CollectionType, Overview, SeriesName, PreferredMetadataLanguage, Path string
	ProductionYear, IndexNumber                                                                      int
	RunTimeTicks                                                                                     int64
	Genres, Artists, AlbumArtists                                                                    []string
	Studios, People                                                                                  []M
	ProviderIDs, ImageTags                                                                           M
	MediaSources                                                                                     []struct {
		Container, Path string
		Size            int64
	}
	CanDownload *bool
}

func (j jellyItem) book(c M, kind string, download bool) (M, error) {
	id := jellyKey(j.ID)
	if id == "" || strings.TrimSpace(j.Name) == "" {
		return nil, bad("Notice Jellyfin incomplète. Inventaire précédent conservé.")
	}
	format := "book"
	switch strings.ToLower(j.Type) {
	case "audiobook", "audio":
		format = "audio"
	case "book":
	default:
		return nil, nil
	}
	by := j.Artists
	if len(by) == 0 {
		by = j.AlbumArtists
	}
	if len(by) == 0 {
		for _, p := range j.People {
			if strings.EqualFold(str(p, "Type"), "Author") || strings.EqualFold(str(p, "Type"), "Writer") {
				by = append(by, str(p, "Name"))
			}
		}
	}
	b := M{"id": "jellyfin:" + digest(id), "provider": "Jellyfin", "readerId": id, "title": j.Name, "formats": []string{format},
		"author": strings.Join(by, ", "), "description": cleanSynopsis(j.Overview), "genre": primaryGenre(j.Genres), "isbn": first(str(j.ProviderIDs, "Isbn"), str(j.ProviderIDs, "ISBN"), str(j.ProviderIDs, "isbn")), "publisher": strings.Join(fieldList(j.Studios, "Name"), ", "), "language": j.PreferredMetadataLanguage}
	if j.ProductionYear > 0 {
		b["year"] = j.ProductionYear
	}
	if j.SeriesName != "" {
		b["seriesName"] = j.SeriesName
		if j.IndexNumber > 0 {
			b["seriesNumber"] = j.IndexNumber
		}
	}
	if format == "book" && kind != "" {
		b["archiveShelf"] = kind
	}
	if sec := j.RunTimeTicks / 10000000; sec > 0 {
		b["duration"] = fmt.Sprintf("%02d:%02d:%02d", sec/3600, sec/60%60, sec%60)
	}
	uri := str(c, "url") + "/Items/" + id
	if str(j.ImageTags, "Primary") != "" {
		b["opdsCover"] = uri + "/Images/Primary?maxWidth=600&tag=" + url.QueryEscape(limit(j.ImageTags["Primary"], 128))
	}
	ext := first(extension(j.Path), j.Container)
	var size int64
	if len(j.MediaSources) == 1 {
		m := j.MediaSources[0]
		ext = first(extension(m.Path), m.Container, ext)
		size = max(m.Size, 0)
	}
	ext = strings.ToLower(ext)
	if download && (j.CanDownload == nil || *j.CanDownload) && len(j.MediaSources) <= 1 && ext != "zip" && compatible(format, ext) {
		b["opdsFiles"] = []M{{"url": uri + "/Download", "ext": ext, "format": format, "bytes": size}}
	}
	return shape(b), nil
}

func (a *App) jellyInventory(ctx context.Context, c M, test bool) ([]M, M, error) {
	s, e := a.jellyAccount(ctx, c)
	if e != nil {
		return nil, nil, e
	}
	base, h := str(c, "url"), s.headers()
	var views struct{ Items []jellyItem }
	_, e = a.fetch(ctx, base+"/UserViews?userId="+s.id, h, nil, &views)
	if e != nil && safeError(e) == "HTTP 404" {
		_, e = a.fetch(ctx, base+"/Users/"+s.id+"/Views", h, nil, &views)
	}
	if e != nil {
		return nil, nil, e
	}
	choices := []M{}
	var keys []string
	names := map[string]string{}
	for _, v := range views.Items {
		if !strings.EqualFold(v.CollectionType, "books") {
			continue
		}
		id := jellyKey(v.ID)
		if id == "" || names[id] != "" || len(names) >= 150 || strings.TrimSpace(v.Name) == "" {
			return nil, nil, bad("Liste des bibliothèques Jellyfin invalide.")
		}
		names[id] = limit(v.Name, 150)
		choices = append(choices, M{"id": id, "name": names[id], "hint": shelfKind(names[id])})
		if str(c, "libraryId") == "" || jellyKey(str(c, "libraryId")) == id {
			keys = append(keys, id)
		}
	}
	report := M{"message": "Connexion à Jellyfin réussie.", "libraries": choices, "shelves": choices}
	if len(choices) == 0 {
		return nil, nil, bad("Aucune bibliothèque de livres accessible à ce compte Jellyfin.")
	}
	if test {
		return nil, report, nil
	}
	if len(keys) == 0 {
		return nil, nil, bad("Bibliothèque Jellyfin inaccessible. Inventaire précédent conservé.")
	}
	var books []M
	seen := map[string]bool{}
	for _, key := range keys {
		kind := libraryKind(c, key, names[key])
		total := -1
		for offset := 0; ; {
			var page struct {
				Items            []jellyItem
				TotalRecordCount *int
				StartIndex       *int
			}
			uri := fmt.Sprintf("%s/Items?UserId=%s&ParentId=%s&Recursive=true&IncludeItemTypes=Book,AudioBook,Audio&Fields=CanDownload,Overview,People,ProviderIds,Studios,MediaSources,Path&EnableUserData=false&EnableTotalRecordCount=true&SortBy=SortName&Limit=150&StartIndex=%d", base, s.id, key, offset)
			if _, e = a.fetch(ctx, uri, h, nil, &page); e != nil {
				return nil, nil, e
			}
			if page.Items == nil || page.TotalRecordCount == nil || *page.TotalRecordCount < 0 || total >= 0 && total != *page.TotalRecordCount || page.StartIndex != nil && *page.StartIndex != offset || *page.TotalRecordCount > 100000 || offset+len(page.Items) > *page.TotalRecordCount || len(page.Items) == 0 && offset < *page.TotalRecordCount {
				return nil, nil, bad("Inventaire Jellyfin incomplet. Inventaire précédent conservé.")
			}
			total = *page.TotalRecordCount
			for _, j := range page.Items {
				book, err := j.book(c, kind, s.download)
				if err != nil {
					return nil, nil, err
				}
				if book == nil {
					continue
				}
				id := str(book, "id")
				if seen[id] || len(books) >= 100000 {
					return nil, nil, bad("Inventaire Jellyfin incohérent. Inventaire précédent conservé.")
				}
				seen[id] = true
				books = append(books, book)
			}
			offset += len(page.Items)
			if offset == total {
				break
			}
		}
	}
	return books, report, nil
}
