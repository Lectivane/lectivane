package core

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Hardcover ranks works. Always use an actual French edition for the displayed
// title, identifier, format, date and artwork, including translated works.
const hcBookFields = `id rating ratings_count contributions(limit:5,where:{contributor_role_id:{_eq:1}}){author{name}}`
const hcEditionFields = `id title language{code2} isbn_13 release_date pages image{url} reading_format_id`

func (a *App) hardcoverQuery(ctx context.Context, query string) (M, error) {
	c := a.config("hardcover")
	if !enabled(c, "hardcover") || str(c, "key") == "" {
		return nil, forbidden
	}
	var result M
	auth := headers{"Authorization": "Bearer " + strings.TrimSpace(strings.TrimPrefix(str(c, "key"), "Bearer "))}
	if _, err := a.fetch(ctx, "https://api.hardcover.app/v1/graphql", auth, M{"query": "query Discovery {" + query + "}"}, &result); err != nil {
		return nil, err
	}
	if len(asList(result["errors"])) > 0 || result["data"] == nil {
		return nil, bad("Classement Hardcover indisponible.")
	}
	return obj(result["data"]), nil
}

func (a *App) hardcoverFeed(ctx context.Context, id string) ([]M, error) {
	today := time.Now().UTC()
	date := today.Format(time.DateOnly)
	rank := map[string]int{}
	formats, order, where := "1,4", "users_count:desc", ""
	switch id {
	case "hcTrending":
		result, err := a.hardcoverQuery(ctx, fmt.Sprintf(`books_trending(from:"%s",to:"%s",limit:100){ids}`, today.AddDate(0, 0, -7).Format(time.DateOnly), date))
		if err != nil {
			return nil, err
		}
		ids := []string{}
		for _, id := range stringsOf(obj(result["books_trending"])["ids"]) {
			if numeric.MatchString(id) && len(ids) < 100 {
				rank[id] = len(ids)
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return nil, bad("Aucune tendance Hardcover disponible.")
		}
		where = "id:{_in:[" + strings.Join(ids, ",") + "]},"
	case "hcRated":
		order = "rating:desc"
		where = "ratings_count:{_gte:100},"
	case "hcAudio":
		formats = "2"
	case "hcNew":
		formats = "1,2,4"
	default:
		return nil, invalid
	}
	filter := fmt.Sprintf(`language:{code2:{_eq:"fr"}},reading_format_id:{_in:[%s]},release_date:{_lte:"%s"},title:{_is_null:false}`, formats, date)
	q := fmt.Sprintf(`books(limit:48,where:{%seditions:{%s}},order_by:{%s}){%s editions(limit:1,where:{%s},order_by:{users_count:desc}){%s}}`, where, filter, order, hcBookFields, filter, hcEditionFields)
	if id == "hcNew" {
		q = fmt.Sprintf(`editions(limit:60,where:{%s,book:{ratings_count:{_gte:15}}},order_by:[{release_date:desc},{users_count:desc}]){%s book{%s}}`, filter, hcEditionFields, hcBookFields)
	}
	data, err := a.hardcoverQuery(ctx, q)
	if err != nil {
		return nil, err
	}
	rows := asList(data["books"])
	if id == "hcNew" {
		rows = asList(data["editions"])
	}
	if id == "hcTrending" {
		sort.SliceStable(rows, func(i, j int) bool { return rank[str(obj(rows[i]), "id")] < rank[str(obj(rows[j]), "id")] })
	}
	return hardcoverBooks(rows, id, "fr", date), nil
}

// Search hits identify works. Resolve their language and media from editions
// in one batched query, preserving the original relevance order.
func (a *App) hardcoverEditions(ctx context.Context, hits []any, lang string, variants bool) ([]M, error) {
	ids := []string{}
	order := map[string]int{}
	for _, hit := range hits {
		key := str(obj(obj(hit)["document"]), "id")
		if !numeric.MatchString(key) || len(ids) >= 20 {
			continue
		}
		order[key] = len(ids)
		ids = append(ids, key)
	}
	if len(ids) == 0 || iso[lang] == "" && (!variants || lang != "any") {
		return nil, nil
	}
	filter := ""
	if lang != "any" {
		filter = fmt.Sprintf(`language:{code2:{_eq:"%s"}},`, lang)
	}
	query := fmt.Sprintf(`books(where:{id:{_in:[%s]}}){%s editions(limit:6,where:{%sreading_format_id:{_in:[1,2,4]},title:{_is_null:false}},order_by:{users_count:desc}){%s}}`, strings.Join(ids, ","), hcBookFields, filter, hcEditionFields)
	data, err := a.hardcoverQuery(ctx, query)
	if err != nil {
		return nil, err
	}
	rows := asList(data["books"])
	sort.SliceStable(rows, func(i, j int) bool { return order[str(obj(rows[i]), "id")] < order[str(obj(rows[j]), "id")] })
	var editions []any
	for _, w := range rows {
		for _, ed := range asList(obj(w)["editions"]) {
			editions = append(editions, combine(obj(ed), M{"book": w}))
		}
	}
	if variants {
		return hardcoverBooks(editions, "variants", lang, ""), nil
	}
	return hardcoverBooks(editions, "search", lang, ""), nil
}

func hardcoverBooks(rows []any, id, lang, date string) []M {
	books := []M{}
	seen := map[string]bool{}
	for _, row := range rows {
		work := obj(row)
		ed := work
		if id == "hcNew" || id == "search" || id == "variants" {
			work = obj(ed["book"])
		} else if editions := asList(work["editions"]); len(editions) > 0 {
			ed = obj(editions[0])
		} else {
			continue
		}
		editionLang := str(obj(ed["language"]), "code2")
		if lang != "any" && editionLang != lang || !numeric.MatchString(str(ed, "id")) || str(ed, "title") == "" || date != "" && str(ed, "release_date") > date {
			continue
		}
		format := "book"
		if number(ed["reading_format_id"]) == 2 {
			format = "audio"
		}
		if id == "hcAudio" && format != "audio" {
			continue
		}
		authors := []string{}
		for _, c := range asList(work["contributions"]) {
			if author := str(obj(obj(c)["author"]), "name"); author != "" {
				authors = append(authors, author)
			}
		}
		key := str(work, "id") + ":" + format
		if id == "variants" {
			key = str(ed, "id")
		}
		if len(authors) == 0 || seen[key] {
			continue
		}
		seen[key] = true
		rating := ""
		if v := float(work["rating"]); v > 0 && v <= 5 {
			rating = fmt.Sprintf("%.2f", v)
		}
		if id == "hcRated" && (rating == "" || number(work["ratings_count"]) < 100) {
			continue
		}
		cover := str(obj(ed["image"]), "url")
		if !strings.HasPrefix(cover, "https://assets.hardcover.app/") {
			cover = ""
		}
		books = append(books, shape(M{"id": "hce:" + str(ed, "id"), "title": ed["title"], "author": strings.Join(authors, ", "), "year": ed["release_date"], "published": ed["release_date"], "language": langNames[editionLang], "cover": cover, "rating": rating, "isbn": ed["isbn_13"], "pages": ed["pages"], "provider": "Hardcover", "formats": []string{format}}))
	}
	return books
}
