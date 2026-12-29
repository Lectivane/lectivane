package core

import (
	"context"
	"database/sql"
)

// Project the request check's resolved shelves onto actual, visible library IDs.
// Do not expose pending requests or favourites as holdings. The client joins
// these references to the inventory, never to an arbitrary download URL.
type volumeReference struct {
	ID        string                 `json:"id"`
	Number    string                 `json:"number"`
	Format    string                 `json:"format"`
	Others    []string               `json:"others,omitempty"`
	Title     string                 `json:"title,omitempty"`
	Author    string                 `json:"author,omitempty"`
	Confirmed bool                   `json:"confirmed,omitempty"`
	Credits   map[string]*copyCredit `json:"credits,omitempty"`
}
type volumeGroup struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Aliases []M               `json:"aliases,omitempty"`
	Volumes []volumeReference `json:"volumes"`
}

// An exceptional OPDS credit may only override a missing author, or a
// conflicting byline verified by an independent edition. A nil credit
// excludes this copy from inference, never from direct catalogue lookup.
type copyCredit struct {
	Author string `json:"author"`
	Signed bool   `json:"signed,omitempty"`
}

func linkIndex(links []M) map[string]M {
	manual := make(map[string]M, len(links))
	for _, link := range links {
		manual[str(link, "bookId")] = link
	}
	return manual
}

func volumeGroups(shelves map[string]*shelfSeries, manual map[string]M) []volumeGroup {
	groups := []volumeGroup{}
	for _, s := range shelves {
		g := volumeGroup{ID: s.id, Name: s.name}
		for _, a := range s.aliases {
			if !yes(a["partial"]) {
				g.Aliases = append(g.Aliases, M{"name": a["name"], "shift": a["shift"]})
			}
		}
		for pos, v := range s.numbered {
			for f, c := range v.copies {
				r := volumeReference{ID: str(obj(c), "id"), Format: f, Number: pos}
				ed := obj(v.editions[f])
				r.Title, r.Author = str(ed, "title"), str(ed, "author")
				r.Confirmed = str(ed, "confirmedBy") != ""
				for _, b := range *v.variants(f) {
					id := str(b, "id")
					if id != r.ID {
						r.Others = append(r.Others, id)
					}
					credit, valid := s.creditFor(b, ed, pos, manual[id])
					if !valid || credit != nil {
						if r.Credits == nil {
							r.Credits = map[string]*copyCredit{}
						}
						r.Credits[id] = credit
					}
				}
				g.Volumes = append(g.Volumes, r)
			}
		}
		if len(g.Volumes) > 0 {
			groups = append(groups, g)
		}
	}
	return groups
}

// A matching position alone is not enough to replace the normal actions
// with "already in the library". Keep ambiguous editions open for review.
func holdingLanguage(b M, format string) string {
	if lang := obj(b[format+"Edition"])["language"]; lang != nil && text(lang) != "" {
		return code(lang)
	}
	return code(b["language"])
}

// Project only references for requests already visible to this user. Partial
// aliases refer to a subcycle and must never redirect another volume.
func requestedCopies(list map[string]*shelfSeries, requests []M, manual map[string]M) M {
	aliases := map[string]seriesAlias{}
	for id, s := range list {
		for _, alias := range s.aliases {
			src := str(alias, "id")
			if src == "" || yes(alias["partial"]) || list[src] != nil {
				continue
			}
			match := seriesAlias{target: id, shift: int(number(alias["shift"]))}
			if previous, found := aliases[src]; found && previous != match {
				match = seriesAlias{} // ambiguous, regardless of iteration order
			}
			aliases[src] = match
		}
	}
	found := M{}
	for _, r := range requests {
		if !among(str(r, "status"), "pending", "waiting", "failed") {
			continue
		}
		b := obj(r["book"])
		id, pos := str(b, "seriesId"), volumeNumber(str(b, "seriesNumber"))
		link := manual[str(b, "id")]
		if link != nil {
			id, pos = str(link, "id"), volumeNumber(str(link, "number"))
		}
		if a, ok := aliases[id]; ok {
			id, pos = a.target, positionShift(pos, a.shift)
		}
		s := list[id]
		if s == nil || pos == "" || s.numbered[pos] == nil {
			continue
		}
		format := str(r, "format")
		if copy := s.matchingCopy(b, format, pos, manual); copy != nil {
			found[format+":"+str(b, "id")] = M{"id": copy["id"], "title": copy["title"]}
		}
	}
	return found
}

// An edit to the series catalogue should not force another transfer of the
// entire library. Only recompute the volume references when their inputs change.
func (a *App) addLibraryVolumes(ctx context.Context, uid int64, version, known string, root M) error {
	return a.libraryVolumeView(ctx, uid, version, known, root, true)
}

func (a *App) libraryVolumeView(ctx context.Context, uid int64, version, known string, root M, includeRequests bool) error {
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	inputs, favorites, err := volumeInputs(ctx, tx, uid)
	if err != nil {
		return err
	}
	revision := digest(text(uid) + "|" + version + "|" + inputs + "|" + favorites)
	root["volumeVersion"] = revision
	if revision == known {
		return nil
	}
	links, _ := root["seriesLinks"].([]M)
	manual := linkIndex(links)
	projection, err := a.projectVolumes(ctx, tx, uid, version, inputs, manual)
	if err != nil {
		return err
	}
	root["libraryVolumes"] = projection.groups
	if requests, ok := root["requests"].([]M); includeRequests && ok && len(requests) > 0 {
		root["requestCopies"] = requestedCopies(projection.list, requests, manual)
	}
	return nil
}

func volumeInputs(ctx context.Context, tx *sql.Tx, uid int64) (string, string, error) {
	var inputs, favorites string
	err := tx.QueryRowContext(ctx, `SELECT json_array(
 (SELECT json_group_array(json_array(id,name,author,total,hardcover_ref)) FROM series_catalog),
 (SELECT json_group_array(json_array(source,target,shift)) FROM series_aliases),
 (SELECT json_group_array(id) FROM series_separate),
 (SELECT json_group_array(json_array(book_id,series_id,position,updated)) FROM series_links JOIN books ON books.id=book_id),
 (SELECT json_group_array(json_array(r.book_id,r.format,r.responsible,b.updated,r.status IN ('pending','waiting','failed'))) FROM requests r JOIN books b ON b.id=r.book_id WHERE r.status IN ('pending','waiting','queued','running','failed')),
 (SELECT json_group_array(json_array(series_id,identity,language,checked)) FROM series_metadata),
 (SELECT language FROM reading_languages WHERE user_id=?1),
 (SELECT json_extract(rules,'$.language') FROM policies WHERE user_id=?1),
 (SELECT json_array(json_extract(config,'$.enabled'),coalesce(json_extract(config,'$.series'),1),
 coalesce(json_extract(config,'$.key'),'')<>'') FROM services WHERE id='hardcover')),
 (SELECT json_group_array(json_array(book_id,updated)) FROM favorites JOIN books ON books.id=book_id WHERE user_id=?1)`, uid).Scan(&inputs, &favorites)
	return inputs, favorites, err
}
