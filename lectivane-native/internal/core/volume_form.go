package core

import (
	"cmp"
	"context"
	"database/sql"
	"html"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Use the same shelf, format and permissions as the final transaction. The
// write path checks again because another user may have requested a volume.
func (a *App) seriesRequestForm(ctx context.Context, u user, q url.Values) (M, error) {
	id, format := q.Get("id"), q.Get("format")
	pos := volumeNumber(q.Get("number"))
	if id == "" || !among(format, "audio", "book") || q.Get("number") != "" && pos == "" {
		return nil, invalid
	}
	policy := a.policy(u.ID)
	rules := obj(policy["rules"])
	if !allowVolumeRequests(rules, format) {
		return nil, forbidden
	}
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	list, err := readSeries(ctx, tx, u.ID, id)
	if err != nil {
		return nil, err
	}
	s := list[id]
	if s == nil {
		return nil, missing
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	kind := s.requestKind(format)
	mode := permission(rules, kind)
	if mode == "deny" {
		return nil, forbidden
	}
	rows := s.requestableVolumes(format, pos)
	if len(rows) == 0 {
		return nil, conflict("Ces tomes sont déjà disponibles ou demandés.")
	}
	p := panel{lang: a.interfaceLanguage(ctx, u)}
	p.volumeSelection(s, format, kind, mode, int(number(policy["daily"])), rows, u.Role == "owner")
	return M{"html": p.String()}, nil
}

func allowVolumeRequests(rules M, format string) bool {
	return format == "audio" && permission(rules, format) != "deny" || format == "book" && anyPrintAllowed(rules)
}

type volumeOption struct {
	position, title string
	order           float64
}

func (s *shelfSeries) requestableVolumes(format, only string) []volumeOption {
	var out []volumeOption
	add := func(pos string, v *shelfVolume) {
		if only != "" && only != pos {
			return
		}
		n, _ := strconv.ParseFloat(pos, 64)
		var title string
		if v != nil {
			if v.owned[format] || v.pending[format] {
				return
			}
			book, _ := v.displayBooks()
			if !yes(book["provisional"]) {
				title = str(book, "title")
			}
			if !v.linked && !strings.HasPrefix(str(book, "id"), "series:") {
				title = first(str(obj(v.editions[format]), "title"), title)
			}
		}
		out = append(out, volumeOption{position: pos, title: title, order: n})
	}
	for key, v := range s.numbered {
		add(key, v)
	}
	for n := 1; n <= min(s.through, maxVolumes); n++ {
		key := strconv.Itoa(n)
		if _, ok := s.numbered[key]; !ok {
			add(key, nil)
		}
	}
	slices.SortFunc(out, func(a, b volumeOption) int { return cmp.Compare(a.order, b.order) })
	return out
}

func (p *panel) requestNote(owner bool) {
	label := "Note pour l’administrateur (facultatif)"
	if owner {
		label = "Note facultative"
	}
	p.WriteString(`<label class="field">` + p.label(label) + `<textarea name="note" rows="2" maxlength="500" placeholder="` + p.label("Langue, édition ou narration souhaitée…") + `"></textarea></label>`)
}

func (p *panel) volumeSelection(s *shelfSeries, format, kind, mode string, daily int, rows []volumeOption, owner bool) {
	maximum := 50
	if daily > 0 {
		maximum = min(maximum, daily)
	}
	category := map[string]string{"book": "Livre", "audio": "Livre audio", "bd": "Bande dessinée", "manga": "Manga"}
	p.WriteString(`<form data-form="seriesRequest" data-id="` + html.EscapeString(s.id) + `" data-format="` + format + `" data-max="` + text(maximum) + `"><h3>` + html.EscapeString(s.name) + " · " + p.label(category[kind]) + "</h3>")
	p.WriteString("<small>" + p.label("Les exemplaires en bibliothèque et les demandes en cours sont exclus. Un tome compte pour une demande."))
	if daily > 0 {
		p.WriteString(p.label(" Limite de ") + text(daily) + p.label(" sur 24 h."))
	}
	p.WriteString("</small>")
	if len(rows) > 1 {
		label := interfaceText(p.lang, "Tout sélectionner")
		if len(rows) > maximum {
			label = interfaceText(p.lang, "Sélectionner les ") + text(maximum) + interfaceText(p.lang, " premiers")
		}
		p.check("checkAll", label, true)
	}
	p.WriteString(`<div class="volumeChecks">`)
	provisional := false
	for i, v := range rows {
		p.WriteString(`<label><input type="checkbox" name="numbers" value="` + html.EscapeString(v.position) + `"`)
		if i < maximum {
			p.WriteString(" checked")
		}
		p.WriteString("><span>" + p.label("Tome ") + html.EscapeString(strings.ReplaceAll(v.position, ".", ",")) + "</span> ")
		if v.title == "" {
			p.WriteString(p.label("Titre à confirmer"))
			provisional = true
		} else {
			p.WriteString(html.EscapeString(v.title))
		}
		p.WriteString("</label>")
	}
	p.WriteString("</div><small>")
	if mode == "auto" {
		p.WriteString(p.label("Approbation automatique. Seuls les fichiers identifiés avec certitude seront lancés."))
	} else if owner {
		p.WriteString(p.label("Vous pourrez choisir le fichier plus tard dans Demandes."))
	} else {
		p.WriteString(p.label("Un administrateur validera chaque demande."))
	}
	if provisional {
		p.WriteString(p.label(" Les titres à confirmer seront vérifiés manuellement."))
	}
	p.WriteString("</small>")
	p.requestNote(owner)
	p.WriteString(`<div data-volume-delivery></div>`)
	p.button("", interfaceText(p.lang, "Envoyer la sélection (")+text(min(len(rows), maximum))+")", "Check", "")
	p.WriteString("</form>")
}
