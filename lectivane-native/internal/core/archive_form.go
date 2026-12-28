package core

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type archiveGroup struct {
	id, name, provider, legacy string
	count                      int
}

// Use the inventory already filtered for this account, with the same
// corrections and grouping keys as the library screen. Decode one record
// at a time, retaining only groups that contain a CBZ or CBR.
func archiveGroups(ctx context.Context, data []byte) ([]archiveGroup, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	var list []archiveGroup
	index := map[string]int{}
	for decoder.More() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var row struct {
			Origin string
			Book   struct{ ArchiveGroup, ArchiveLegacyGroup, SeriesName, Title, Provider string }
		}
		if err := decoder.Decode(&row); err != nil {
			return nil, err
		}
		b := row.Book
		if !archiveKey(b.ArchiveGroup) {
			continue
		}
		if i, ok := index[b.ArchiveGroup]; ok {
			list[i].count++
			continue
		}
		index[b.ArchiveGroup] = len(list)
		list = append(list, archiveGroup{id: b.ArchiveGroup, legacy: b.ArchiveLegacyGroup, name: first(b.SeriesName, b.Title), provider: first(b.Provider, row.Origin), count: 1})
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	return list, nil
}

func (a *App) archiveForm(ctx context.Context, u user) (M, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	version, data, err := a.library(ctx, u.ID, "")
	if err != nil {
		return nil, err
	}
	groups, err := archiveGroups(ctx, data)
	if err != nil {
		return nil, err
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	p.archiveChoices(groups, a.config("archiveLabels"), version)
	return M{"html": p.String()}, nil
}

func (p *panel) archiveChoices(groups []archiveGroup, labels M, version string) {
	order := collate.New(language.French)
	slices.SortStableFunc(groups, func(x, y archiveGroup) int {
		if a := order.CompareString(x.provider, y.provider); a != 0 {
			return a
		}
		return order.CompareString(x.name, y.name)
	})
	p.WriteString(`<form data-form="archiveLabels"><input type="hidden" name="revision" value="` + digest(version+encoded(labels)) + `">`)
	p.paragraph("Choisissez une catégorie par série ou par titre isolé. Ce choix passe avant le classement automatique pour tous les lecteurs. Les fichiers et les droits restent inchangés.")
	p.WriteString(`<div class="archiveList">`)
	options := append([]formOption{{"", "Suivre le classement automatique"}}, printCategories...)
	for _, g := range groups {
		unit := "notice"
		if g.count > 1 {
			unit = "notices"
		}
		caption := first(g.name, interfaceText(p.lang, "Sans série")) + " · " + g.provider + " · " + text(g.count) + " " + interfaceText(p.lang, unit)
		p.choose(g.id, caption, first(str(labels, g.id), str(labels, g.legacy)), options...)
	}
	p.WriteString("</div>")
	p.note("En cas de doute, les titres restent visibles dans « À classer ».")
	p.button("", "Enregistrer les catégories", "Check", "")
	p.WriteString("</form>")
}

func archiveKey(s string) bool { return len(s) == 64 && strings.Trim(s, "0123456789abcdef") == "" }

func validateArchiveLabels(labels M) error {
	if labels == nil || len(labels) > 2000 {
		return invalid
	}
	for key, label := range labels {
		if !archiveKey(key) || !among(text(label), "manga", "bd", "book") {
			return invalid
		}
	}
	return nil
}

// These settings only affect presentation. Migrate old per-server labels
// to their individual groups without dropping labels outside this inventory.
func (a *App) saveArchiveLabels(ctx context.Context, u user, b M) error {
	if !a.canManageInstance(u) {
		return forbidden
	}
	if _, present := b["fields"]; !present {
		labels, _ := b["labels"].(M)
		if err := validateArchiveLabels(labels); err != nil {
			return err
		}
		return a.put(ctx, "archiveLabels", labels)
	}
	fields := obj(b["fields"])
	version, data, err := a.library(ctx, u.ID, "")
	if err != nil {
		return err
	}
	groups, err := archiveGroups(ctx, data)
	if err != nil {
		return err
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		var raw string
		if err := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT config FROM services WHERE id='archiveLabels'),'{}')`).Scan(&raw); err != nil {
			return err
		}
		labels := decode(raw)
		if str(fields, "revision") != digest(version+encoded(labels)) {
			return conflict("Actualisez la page.")
		}
		if len(fields) != len(groups)+1 {
			return invalid
		}
		for _, g := range groups {
			value, ok := fields[g.id].(string)
			if !ok {
				return invalid
			}
			if archiveKey(g.legacy) {
				delete(labels, g.legacy)
			}
			if value == "" {
				delete(labels, g.id)
			} else {
				labels[g.id] = value
			}
		}
		if err := validateArchiveLabels(labels); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, upsertService, "archiveLabels", encoded(labels))
		return err
	})
}
