package core

import (
	"context"
	"database/sql"
)

// Project the request check's resolved shelves onto actual, visible library IDs.
// Do not expose pending requests or favourites as holdings. The client joins
// these references to the inventory, never to an arbitrary download URL.
type volumeReference struct {
	ID        string   `json:"id"`
	Number    string   `json:"number"`
	Format    string   `json:"format"`
	Others    []string `json:"others,omitempty"`
	Title     string   `json:"title,omitempty"`
	Author    string   `json:"author,omitempty"`
	Confirmed bool     `json:"confirmed,omitempty"`
}
type volumeGroup struct {
	Name    string            `json:"name"`
	Aliases []M               `json:"aliases,omitempty"`
	Volumes []volumeReference `json:"volumes"`
}

func volumeGroups(shelves map[string]*shelfSeries) []volumeGroup {
	groups := []volumeGroup{}
	for _, s := range shelves {
		g := volumeGroup{Name: s.name}
		for _, a := range s.aliases {
			if !yes(a["partial"]) {
				g.Aliases = append(g.Aliases, M{"name": a["name"], "shift": a["shift"]})
			}
		}
		for pos, v := range s.numbered {
			for f, c := range v.copies {
				r := volumeReference{ID: str(obj(c), "id"), Format: f, Number: pos, Others: v.alternates[f]}
				if ed := obj(v.editions[f]); len(ed) > 0 {
					r.Title, r.Author = str(ed, "title"), str(ed, "author")
					r.Confirmed = str(ed, "confirmedBy") != ""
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

// An edit to the series catalogue should not force another transfer of the
// entire library. Only recompute the volume references when their inputs change.
func (a *App) addLibraryVolumes(ctx context.Context, uid int64, version, known string, root M) error {
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var inputs string
	err = tx.QueryRowContext(ctx, `SELECT json_array(
 (SELECT json_group_array(json_array(id,name,author,total,hardcover_ref)) FROM series_catalog),
 (SELECT json_group_array(json_array(source,target,shift)) FROM series_aliases),
 (SELECT json_group_array(id) FROM series_separate),
 (SELECT json_group_array(json_array(book_id,series_id,position,updated)) FROM series_links JOIN books ON books.id=book_id),
 (SELECT json_group_array(json_array(book_id,updated)) FROM favorites JOIN books ON books.id=book_id WHERE user_id=?1),
 (SELECT json_group_array(json_array(book_id,format)) FROM requests WHERE status IN ('pending','waiting','queued','running','failed')),
 (SELECT json_group_array(json_array(series_id,identity,language,checked)) FROM series_metadata),
 (SELECT language FROM reading_languages WHERE user_id=?1),
 (SELECT json_extract(rules,'$.language') FROM policies WHERE user_id=?1),
 (SELECT json_array(json_extract(config,'$.enabled'),coalesce(json_extract(config,'$.series'),1),
 coalesce(json_extract(config,'$.key'),'')<>'') FROM services WHERE id='hardcover'))`, uid).Scan(&inputs)
	if err != nil {
		return err
	}
	revision := digest(text(uid) + "|" + version + "|" + inputs)
	root["volumeVersion"] = revision
	if revision == known {
		return nil
	}
	list, err := readSeries(ctx, tx, uid, "")
	if err != nil {
		return err
	}
	root["libraryVolumes"] = volumeGroups(list)
	return nil
}
