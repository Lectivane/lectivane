package core

import (
	"context"
	"regexp"
	"strings"
)

var chapterNumber = regexp.MustCompile(`(?i)^(?:(?:chapter|volume|tome|chapitre)\s*)?\d+(?:\.\d+)?$`)

func (a *App) kavita(ctx context.Context, c M, test bool) ([]M, error) {
	h := credentials(c)
	base := str(c, "url")
	filter := str(c, "libraryId")
	seen := map[string]bool{}
	books := []M{}
	for page := 1; page <= 2000; page++ {
		var series []M
		hdr, e := a.fetch(ctx, base+"/api/Series/all-v2?PageSize=100&PageNumber="+text(page), h, M{"statements": []M{}, "combination": 0, "limitTo": 0}, &series)
		if e != nil {
			return nil, e
		}
		if series == nil {
			return nil, invalid
		}
		if test {
			return nil, nil
		}
		for _, s := range series {
			id := str(s, "id")
			if !numeric.MatchString(id) || seen[id] {
				return nil, bad("Pagination Kavita incorrecte.")
			}
			seen[id] = true
			if filter != "" && filter != str(s, "libraryId") {
				continue
			}
			var volumes []M
			if _, e = a.fetch(ctx, base+"/api/Series/volumes?seriesId="+id, h, nil, &volumes); e != nil {
				return nil, e
			}
			if volumes == nil {
				return nil, bad("Volumes Kavita indisponibles.")
			}
			var fallback M
			for _, v := range volumes {
				for _, item := range asList(v["chapters"]) {
					ch := obj(item)
					key := str(ch, "id")
					if !numeric.MatchString(key) {
						return nil, invalid
					}
					writers := fieldList(ch["writers"], "name")
					if len(writers) == 0 {
						if fallback == nil {
							if _, e = a.fetch(ctx, base+"/api/Series/metadata?seriesId="+id, h, nil, &fallback); e != nil {
								return nil, e
							}
						}
						writers = fieldList(fallback["writers"], "name")
					}
					title := first(str(ch, "titleName"), str(ch, "title"))
					if title == "" || chapterNumber.MatchString(title) {
						title = str(s, "name")
					}
					b := shape(M{"id": "kavita:" + digest(id+"-"+key), "title": title, "author": strings.Join(writers, ", "), "isbn": first(str(ch, "isbn"), str(ch, "isbn13")), "language": first(str(ch, "language"), str(s, "language")), "description": ch["summary"], "year": ch["releaseDate"], "formats": []string{"book"}, "provider": "Kavita", "opdsCover": base + "/api/Image/series-cover?seriesId=" + id, "readerId": M{"library": s["libraryId"], "series": s["id"], "chapter": ch["id"]}})
					// Kavita downloads one chapter, which can consist of multiple images.
					files := asList(ch["files"])
					ext := ""
					if len(files) == 1 {
						ext = extension(str(obj(files[0]), "filePath"))
					}
					attachBookFile(b, base+"/api/Download/chapter?chapterId="+key, ext)
					// A chapter number is not a volume number.
					if n := volumeNumber(first(str(v, "minNumber"), str(v, "number"), str(v, "name"))); n != "" && n != "0" &&
						(str(v, "maxNumber") == "" || volumeNumber(str(v, "maxNumber")) == n) {
						b["seriesName"], b["seriesNumber"] = str(s, "name"), n
						setSeries(b)
					}
					books = append(books, b)
				}
			}
		}
		p := decode(hdr.Get("Pagination"))
		pages := number(first(str(p, "totalPages"), str(p, "TotalPages")))
		if pages > 0 && int64(page) >= pages || pages == 0 && len(series) < 100 {
			return books, nil
		}
		if len(series) == 0 {
			return nil, bad("Inventaire Kavita incomplet.")
		}
	}
	return nil, bad("Pagination Kavita trop longue.")
}
func (a *App) komga(ctx context.Context, c M, test bool) ([]M, M, error) {
	h := credentials(c)
	base := str(c, "url") + "/api/v1/"
	filter := str(c, "libraryId")
	var list []M
	if _, e := a.fetch(ctx, base+"libraries", h, nil, &list); e != nil {
		return nil, nil, e
	}
	choices := []M{}
	types := map[string]string{}
	valid := false
	for _, l := range list {
		if yes(l["unavailable"]) {
			continue
		}
		id := str(l, "id")
		if !komgaKey.MatchString(id) {
			return nil, nil, invalid
		}
		name := first(limit(l["name"], 150), id)
		choices = append(choices, M{"id": id, "name": name, "hint": shelfKind(name)})
		types[id] = libraryKind(c, id, name)
		if filter == "" || filter == id {
			valid = true
		}
	}
	if !valid {
		return nil, nil, bad("Bibliothèque Komga indisponible pour ce compte.")
	}
	all := []M{{"deleted": M{"operator": "isFalse"}}}
	if filter != "" {
		all = append(all, M{"libraryId": M{"operator": "is", "value": filter}})
	}
	series := map[string]M{}
	books := []M{}
	seenError := bad("Pagination Komga incorrecte ou incomplète.")
	for _, kind := range []string{"series", "books"} {
		if test && kind == "series" {
			continue
		}
		seen := map[string]bool{}
		size := "100"
		if test {
			size = "1"
		}
		for page := 0; ; page++ {
			if page >= 2000 {
				return nil, nil, seenError
			}
			var data M
			if _, e := a.fetch(ctx, base+kind+"/list?page="+text(page)+"&size="+size, h, M{"condition": M{"allOf": all}}, &data); e != nil {
				return nil, nil, e
			}
			rows, ok := data["content"].([]any)
			_, lastOK := data["last"].(bool)
			if !ok || !lastOK || str(data, "number") != text(page) {
				return nil, nil, seenError
			}
			for _, v := range rows {
				row := obj(v)
				key := str(row, "id")
				if !komgaKey.MatchString(key) || seen[key] {
					return nil, nil, seenError
				}
				seen[key] = true
				if yes(row["deleted"]) || filter != "" && str(row, "libraryId") != filter {
					continue
				}
				m := obj(row["metadata"])
				media := obj(row["media"])
				if kind == "series" {
					series[key] = M{"language": m["language"], "publisher": m["publisher"], "genre": primaryGenre(m["genres"]), "seriesName": first(str(m, "title"), str(row, "name")), "seriesTotal": m["totalBookCount"]}
					continue
				}
				if among(str(media, "status"), "ERROR", "UNSUPPORTED") {
					continue
				}
				authors := []string{}
				for _, it := range asList(m["authors"]) {
					av := obj(it)
					if among(canonical(str(av, "role")), "writer", "author", "auteur", "scenariste") {
						authors = append(authors, str(av, "name"))
					}
				}
				if len(authors) == 0 {
					authors = fieldList(m["authors"], "name")
				}
				b := shape(combine(series[str(row, "seriesId")], M{"id": "komga:" + digest(key), "title": first(str(m, "title"), str(row, "name")), "author": strings.Join(authors, ", "), "isbn": m["isbn"], "year": m["releaseDate"], "published": m["releaseDate"], "description": m["summary"], "pages": media["pagesCount"], "formats": []string{"book"}, "provider": "Komga", "opdsCover": base + "books/" + key + "/thumbnail", "readerId": key}))
				ext := first(opdsTypes[str(media, "mediaType")], extension(str(row, "url")), extension(str(row, "name")))
				attachBookFile(b, base+"books/"+key+"/file", ext)
				if size := number(row["sizeBytes"]); size > 0 {
					obj(asList(b["opdsFiles"])[0])["bytes"] = size
				}
				if str(b, "seriesName") != "" {
					b["seriesNumber"] = first(str(m, "number"), str(m, "numberSort"), str(row, "number"))
					setSeries(b)
				}
				if kind := types[str(row, "libraryId")]; kind != "" {
					b["archiveShelf"] = kind
				}
				books = append(books, b)
			}
			if test {
				break
			}
			if yes(data["last"]) {
				if data["totalElements"] != nil && number(data["totalElements"]) != int64(len(seen)) {
					return nil, nil, seenError
				}
				break
			}
			if len(rows) == 0 {
				return nil, nil, seenError
			}
		}
	}
	return books, M{"message": "Connexion à Komga réussie.", "libraries": choices}, nil
}
