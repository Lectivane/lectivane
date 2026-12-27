package core

import (
	"context"
	"fmt"
	"strings"
)

func audioHeaders(c M) headers {
	return headers{"Authorization": "Bearer " + str(c, "key")}
}

type audioItem struct {
	ID, MediaType, LibraryID string
	IsMissing, IsInvalid     bool
	Media                    struct {
		NumAudioFiles *int
		NumTracks     int
		Duration      float64
		CoverPath     string
		AudioFiles    []struct {
			Ino      string
			Exclude  bool
			Metadata struct {
				Filename string
				Size     int64
			}
		}
		Metadata M
	}
}

func (item audioItem) book(base string) (M, error) {
	if item.IsMissing || item.IsInvalid || item.MediaType == "podcast" {
		return nil, nil
	}
	media := item.Media
	if item.MediaType != "book" || media.Metadata == nil || media.NumAudioFiles == nil && media.NumTracks < 1 && media.AudioFiles == nil {
		return nil, bad("Notice Audiobookshelf incomplète. Inventaire précédent conservé.")
	}
	if media.NumAudioFiles != nil && *media.NumAudioFiles < 1 || media.AudioFiles != nil && len(media.AudioFiles) == 0 {
		return nil, nil
	}
	m := media.Metadata
	if str(m, "title") == "" {
		return nil, nil
	}
	b := M{"id": "audiobookshelf:" + digest(item.ID), "readerId": item.ID, "provider": "Audiobookshelf", "formats": []string{"audio"},
		"title": m["title"], "author": first(str(m, "authorName"), strings.Join(fieldList(m["authors"], "name"), ", ")),
		"narrator": first(str(m, "narratorName"), strings.Join(stringsOf(m["narrators"]), ", ")),
		"year":     m["publishedYear"], "isbn": m["isbn"], "publisher": m["publisher"], "language": m["language"], "genre": primaryGenre(m["genres"]), "description": plain(str(m, "description"))}
	if series := asList(m["series"]); len(series) == 1 {
		v := obj(series[0])
		b["seriesName"], b["seriesNumber"] = v["name"], v["sequence"]
	} else if name, num, ok := strings.Cut(str(m, "seriesName"), " #"); ok && volumeNumber(num) != "" {
		b["seriesName"], b["seriesNumber"] = name, num
	}
	if n := int64(media.Duration); n > 0 {
		b["duration"] = fmt.Sprintf("%02d:%02d:%02d", n/3600, n/60%60, n%60)
	}
	if media.CoverPath != "" {
		b["opdsCover"] = base + "/items/" + item.ID + "/cover?width=600"
	}
	// Never present a single chapter as the complete audiobook.
	if len(media.AudioFiles) == 1 {
		file := media.AudioFiles[0]
		ext := extension(file.Metadata.Filename)
		if !file.Exclude && subjectPattern.MatchString(file.Ino) && compatible("audio", ext) && ext != "zip" {
			b["opdsFiles"] = []M{{"url": base + "/items/" + item.ID + "/file/" + file.Ino, "format": "audio", "ext": ext, "bytes": max(file.Metadata.Size, 0)}}
		}
	}
	return shape(b), nil
}

// Work from a complete, paginated snapshot. Never replace the last good
// catalogue with a truncated response or a HTML login page.
func (a *App) audioInventory(ctx context.Context, c M, test bool) ([]M, M, error) {
	base := str(c, "url") + "/api"
	h := audioHeaders(c)
	var catalog struct{ Libraries []M }
	if _, err := a.fetch(ctx, base+"/libraries", h, nil, &catalog); err != nil {
		return nil, nil, err
	}
	scope := str(c, "libraryId")
	var choices []M
	found := false
	for _, lib := range catalog.Libraries {
		if str(lib, "mediaType") != "book" {
			continue
		}
		key := str(lib, "id")
		if !komgaKey.MatchString(key) {
			return nil, nil, invalid
		}
		choices = append(choices, M{"id": key, "name": first(limit(lib["name"], 150), key)})
		if key == scope || scope == "" {
			found = true
		}
	}
	if !found {
		return nil, nil, bad("Aucune bibliothèque de livres accessible. Vérifiez le compte de la clé API et la sélection.")
	}
	report := M{"libraries": choices, "message": "Connexion à Audiobookshelf réussie. Choisissez les bibliothèques à synchroniser."}
	if test {
		return nil, report, nil
	}
	var books []M
	seen := map[string]bool{}
	skipped := 0
	for _, lib := range choices {
		id := str(lib, "id")
		if scope != "" && scope != id {
			continue
		}
		total, offset := -1, 0
		for page := 0; ; page++ {
			var data struct {
				Results []audioItem
				Total   *int
				Page    *int
			}
			compact := 1
			if yes(c["shareFiles"]) || yes(c["askFiles"]) {
				compact = 0
			}
			uri := fmt.Sprintf("%s/libraries/%s/items?minified=%d&limit=100&page=%d", base, id, compact, page)
			if _, err := a.fetch(ctx, uri, h, nil, &data); err != nil {
				return nil, nil, err
			}
			if data.Results == nil || data.Total == nil || *data.Total < 0 || *data.Total > 1000000 || total >= 0 && total != *data.Total || data.Page != nil && *data.Page != page {
				return nil, nil, bad("Pagination Audiobookshelf incohérente. Inventaire précédent conservé.")
			}
			total = *data.Total
			for _, item := range data.Results {
				if !komgaKey.MatchString(item.ID) || seen[item.ID] || item.LibraryID != "" && item.LibraryID != id {
					return nil, nil, bad("Notice Audiobookshelf incohérente ou en double.")
				}
				seen[item.ID] = true
				b, err := item.book(base)
				if err != nil {
					return nil, nil, err
				}
				if b != nil {
					books = append(books, b)
				} else if item.MediaType == "book" && str(item.Media.Metadata, "title") == "" {
					skipped++
				}
			}
			offset += len(data.Results)
			if offset == total {
				break
			}
			if offset > total || len(data.Results) == 0 || page >= 9999 {
				return nil, nil, bad("Catalogue Audiobookshelf incomplet. Inventaire précédent conservé.")
			}
		}
	}
	report["skipped"] = skipped
	return books, report, nil
}

func (a *App) audioWebLogin(ctx context.Context, base, name, password string) (M, headers, error) {
	var response M
	if _, e := a.fetch(ctx, base+"/login", nil, M{"username": name, "password": password}, &response); e != nil {
		return nil, nil, e
	}
	profile := obj(response["user"])
	token := first(str(profile, "accessToken"), str(profile, "token"))
	if token == "" || !strings.EqualFold(name, str(profile, "username")) || yes(profile["isLocked"]) || profile["isActive"] == false || !subjectPattern.MatchString(str(profile, "id")) {
		return nil, nil, unauthorized
	}
	return profile, headers{"Authorization": "Bearer " + token}, nil
}
