package core

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// All calls use the same fixed host, pace and budgets. The lock is cancellable
// so obsolete searches do not queue up when a reader edits the query.
type comicVineAPI struct {
	gate      chan struct{}
	next      time.Time
	calls     map[string][]time.Time
	blocked   map[string]time.Time
	responses map[string]vineResponse
}
type vineResponse struct {
	at   time.Time
	data []byte
}

func newComicVineAPI() *comicVineAPI {
	return &comicVineAPI{gate: make(chan struct{}, 1), calls: map[string][]time.Time{}, blocked: map[string]time.Time{}, responses: map[string]vineResponse{}}
}

const vineIssueFields = "id,name,issue_number,volume,cover_date,image,description,deck,person_credits"

var vineNumber = regexp.MustCompile(`^(.+?)\s*#([0-9]{1,4})$`)
var vineDate = regexp.MustCompile(`^[1-9][0-9]{3}-[0-9]{2}-[0-9]{2}$`)

func (a *App) vineFetch(ctx context.Context, c M, resource string, params url.Values, force bool) ([]any, error) {
	key := strings.TrimSpace(str(c, "key"))
	if key == "" || !enabled(c, "comicvine") {
		return nil, bad("Activez Comic Vine et renseignez votre clé API.")
	}
	if !among(resource, "search", "issues") {
		return nil, invalid
	}
	params.Set("api_key", key)
	params.Set("format", "json")
	uri := "https://comicvine.gamespot.com/api/" + resource + "/?" + params.Encode()
	ref := digest(uri)
	v := a.comicVine
	select {
	case v.gate <- struct{}{}:
		defer func() { <-v.gate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if item, ok := v.responses[ref]; !force && ok && time.Since(item.at) < 30*time.Minute {
		return asList(decode(item.data)["results"]), nil
	}
	if wait := time.Until(v.next); wait > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
	current := time.Now()
	times := v.calls[resource]
	for len(times) > 0 && current.Sub(times[0]) >= time.Hour {
		times = times[1:]
	}
	quota := fail{429, "Limite de requêtes Comic Vine atteinte. Réessayez plus tard."}
	if len(times) >= 200 || current.Before(v.blocked[resource]) {
		return nil, quota
	}
	v.calls[resource] = append(times, current)
	v.next = current.Add(time.Second)
	invalidKey := bad("Clé Comic Vine refusée. Vérifiez la clé dans votre compte Comic Vine.")
	res, e := httpRequest(ctx, a.client, "GET", uri, headers{"Accept": "application/json"}, nil)
	if e != nil {
		switch safeError(e) {
		case "HTTP 401":
			return nil, invalidKey
		case "HTTP 403":
			return nil, fail{502, "Comic Vine refuse l’accès. Vérifiez votre clé et les limites du service."}
		case "HTTP 429":
			v.blocked[resource] = current.Add(time.Minute)
			return nil, quota
		}
		return nil, fail{502, "Comic Vine est inaccessible. Réessayez plus tard."}
	}
	defer res.Body.Close()
	data, e := readLimited(res.Body, 2<<20)
	problem := fail{502, "Réponse inattendue de Comic Vine."}
	if e != nil {
		return nil, problem
	}
	doc := decode(data)
	switch number(doc["status_code"]) {
	case 100:
		return nil, invalidKey
	case 107:
		v.blocked[resource] = current.Add(time.Minute)
		return nil, quota
	case 1:
	default:
		return nil, problem
	}
	rows, ok := doc["results"].([]any)
	if !ok {
		return nil, problem
	}
	if !force && len(data) <= 512<<10 {
		if len(v.responses) >= 32 {
			oldest := ""
			for k, r := range v.responses {
				if oldest == "" || r.at.Before(v.responses[oldest].at) {
					oldest = k
				}
			}
			delete(v.responses, oldest)
		}
		v.responses[ref] = vineResponse{current, data}
	}
	return rows, nil
}

func (a *App) testComicVine(ctx context.Context, c M) (any, error) {
	_, err := a.vineFetch(ctx, c, "issues", url.Values{"limit": {"1"}, "field_list": {"id"}}, true)
	if err != nil {
		return nil, err
	}
	return M{"message": "Clé acceptée. Le catalogue Comic Vine est accessible."}, nil
}

func vineIssue(row M) M {
	id := number(row["id"])
	series := limit(obj(row["volume"])["name"], 150)
	pos := limit(row["issue_number"], 20)
	name := limit(row["name"], 140)
	if id <= 0 || series == "" || pos == "" && name == "" {
		return nil
	}
	title := series
	if pos != "" {
		title += " — Tome " + pos
	}
	if name != "" && canonical(name) != canonical(series) {
		title += " · " + name
	}
	b := M{"id": "cv:" + text(id), "title": title, "provider": "Comic Vine", "genre": "Bande dessinée", "formats": []string{"book"}, "description": cleanSynopsis(first(str(row, "description"), str(row, "deck")))}
	if num := volumeNumber(pos); num != "" {
		b["seriesName"], b["seriesNumber"] = series, num
	}
	if date := str(row, "cover_date"); vineDate.MatchString(date) {
		b["year"] = date[:4]
	}
	var authors []string
	for _, credit := range asList(row["person_credits"]) {
		person := obj(credit)
		if strings.Contains(canonical(str(person, "role")), "writer") && str(person, "name") != "" {
			authors = append(authors, str(person, "name"))
		}
	}
	b["author"] = strings.Join(authors, ", ")
	image := obj(row["image"])
	for _, field := range []string{"medium_url", "small_url", "super_url", "original_url"} {
		src, err := url.Parse(str(image, field))
		if err == nil && src.Scheme == "https" && src.User == nil && among(src.Host, "comicvine.gamespot.com", "comicvine1.cbsistatic.com") && strings.HasPrefix(src.Path, "/a/uploads/") && !strings.Contains(src.Path, "/scale_avatar/") && !strings.Contains(src.Path, "/no-cover") {
			b["cover"] = src.String()
			break
		}
	}
	return shape(b)
}

// A volume identifies a publishing run. Restrict results to the name and
// number actually requested, and let the administrator resolve reprints.
func (a *App) comicVineVolume(ctx context.Context, c M, series, pos string) ([]M, error) {
	if pos = volumeNumber(pos); pos == "" || canonical(series) == "" {
		return nil, nil
	}
	vols, e := a.vineFetch(ctx, c, "search", url.Values{"query": {series}, "resources": {"volume"}, "limit": {"20"}, "field_list": {"id,name"}}, false)
	if e != nil {
		return nil, e
	}
	var books []M
	runs := 0
	for _, raw := range vols {
		row := obj(raw)
		if canonical(str(row, "name")) != canonical(series) || number(row["id"]) <= 0 {
			continue
		}
		filter := "volume:" + text(number(row["id"])) + ",issue_number:" + pos
		issues, err := a.vineFetch(ctx, c, "issues", url.Values{"filter": {filter}, "limit": {"10"}, "field_list": {vineIssueFields}}, false)
		if err != nil {
			if len(books) > 0 {
				break
			}
			return nil, err
		}
		for _, issue := range issues {
			m := obj(issue)
			if number(obj(m["volume"])["id"]) != number(row["id"]) {
				continue
			}
			if b := vineIssue(m); b != nil && b["seriesNumber"] == pos && canonical(str(b, "seriesName")) == canonical(series) {
				books = append(books, b)
			}
		}
		runs++
		if runs == 2 {
			break
		}
	}
	return books, nil
}

func (a *App) comicVineSearch(ctx context.Context, c M, q string) ([]M, error) {
	match := volumeTitle.FindStringSubmatch(q)
	if match == nil {
		match = vineNumber.FindStringSubmatch(q)
	}
	if match != nil && !volumeRange.MatchString(q) {
		return a.comicVineVolume(ctx, c, match[1], match[2])
	}
	rows, err := a.vineFetch(ctx, c, "search", url.Values{"query": {q}, "resources": {"issue"}, "field_list": {vineIssueFields}, "limit": {"20"}}, false)
	if err != nil {
		return nil, err
	}
	var books []M
	for _, item := range rows {
		if b := vineIssue(obj(item)); b != nil {
			books = append(books, b)
		}
	}
	return books, nil
}
