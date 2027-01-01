package core

import (
	"cmp"
	"context"
	"database/sql"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

const seriesVolumePageSize = 48

// A detail and its index must use the same snapshot. No reading preferences,
// private volumes, or generated HTML are retained in the shared cache.
func (a *App) browserShelves(ctx context.Context, uid int64) (map[string]*shelfSeries, error) {
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	inputs, _, err := volumeInputs(ctx, tx, uid)
	if err != nil {
		return nil, err
	}
	links, err := rowsOf(ctx, tx, seriesLinksSQL)
	if err != nil {
		return nil, err
	}
	snapshot, err := a.projectVolumes(ctx, tx, uid, "", inputs, linkIndex(links))
	if err != nil {
		return nil, err
	}
	return snapshot.list, nil
}

func (a *App) seriesBrowser(ctx context.Context, u user, q url.Values) (M, error) {
	id := q.Get("id")
	index := q.Get("view") == "index"
	format := first(q.Get("format"), "book")
	page, err := strconv.ParseUint(first(q.Get("page"), "0"), 10, 31)
	if err != nil || !among(format, "book", "audio") || !index && id == "" || !among(q.Get("only"), "", "all", "missing") {
		return nil, invalid
	}
	list, err := a.browserShelves(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	out := M{"account": u.ID}
	if index {
		items := make([]M, 0, len(list))
		for _, s := range list {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			items = append(items, s.browserSummary(u.Admin == 1))
		}
		slices.SortFunc(items, func(a, b M) int {
			return cmp.Or(strings.Compare(str(a, "name"), str(b, "name")), strings.Compare(str(a, "id"), str(b, "id")))
		})
		out["series"] = items
	}
	if id == "" {
		return out, nil
	}
	s := list[id]
	if s == nil {
		for _, candidate := range list {
			if candidate.hasAlias(id) {
				s = candidate
				break
			}
		}
	}
	if s == nil {
		if index {
			return out, nil
		}
		return nil, missing
	}
	rules := obj(a.policy(u.ID)["rules"])
	opts := volumeDisplay{format: format, page: int(page), missing: q.Get("only") == "missing", admin: u.Admin == 1,
		canMerge: len(list) > 1, provider: !a.cfg.Offline && hcSeriesEnabled(a.config("hardcover")),
		blocked: permission(rules, s.requestKind(format)) == "deny"}
	out["detail"] = s.volumeDisplay(a.interfaceLanguage(ctx, u), opts)
	return out, nil
}

func (s *shelfSeries) requestKind(format string) string {
	if format == "audio" {
		return format
	}
	return mediaProfile(M{"genre": s.comicGenre(), "title": s.name}, format)
}

// Keep filtering instant, including alias and edition searches, without
// serializing every linked book, alternate cover, ISBN and pending state.
func (s *shelfSeries) browserSummary(admin bool) M {
	m := s.describe()
	volumes := m["volumes"].([]M)
	var tokens strings.Builder
	seen := map[string]bool{}
	add := func(v string) {
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		if tokens.Len() > 0 {
			tokens.WriteByte(' ')
		}
		tokens.WriteString(v)
	}
	add(s.name)
	add(s.author)
	aliases := make([]string, 0, len(s.aliases))
	for _, a := range s.aliases {
		add(str(a, "name"))
		aliases = append(aliases, str(a, "id"))
	}
	var previews []M
	for i, v := range volumes {
		add(str(v, "title"))
		for _, f := range []string{"book", "audio"} {
			add(str(obj(obj(v["editions"])[f]), "title"))
		}
		if admin && i < 20 {
			previews = append(previews, M{"number": v["number"], "title": v["title"]})
		}
	}
	jackets := M{}
	for _, f := range []string{"book", "audio"} {
		c := obj(m["counts"])[f].(seriesSummary)
		if c.Jacket >= 0 {
			v := volumes[c.Jacket]
			if str(v, "title") != "" {
				jackets[f] = volumeCover(volumeEdition(v, f), f, str(m, "genre"))
			}
		}
	}
	out := M{"id": s.id, "name": s.name, "author": s.author, "genre": m["genre"], "total": s.total, "through": s.through,
		"counts": m["counts"], "jackets": jackets, "search": tokens.String(), "aliases": aliases}
	out["mediaKind"] = mediaProfile(M{"genre": m["genre"], "title": s.name}, "book")
	if admin {
		out["localTotal"] = s.metadata["localTotal"]
		out["preview"] = previews
		out["more"] = len(volumes) > 20
	}
	if s.lang != "" {
		out["language"] = s.lang
	}
	if s.reference != "" {
		out["reference"] = s.reference
	}
	if s.metadata["retry"] != nil {
		out["retry"] = s.metadata["retry"]
	}
	return out
}
