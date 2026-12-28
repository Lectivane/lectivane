package core

import (
	"html"
	"strings"
)

// panel builds a fragment for the current account. Markup, control names and
// attributes come from code. Values and labels are always escaped as text.
type panel struct {
	strings.Builder
	lang string
}

type formOption struct{ value, label string }

func (p *panel) label(source string) string { return html.EscapeString(interfaceText(p.lang, source)) }

func (p *panel) check(key, label string, checked bool) {
	p.WriteString(`<label class="check"><input type="checkbox" name="` + key + `"`)
	if checked {
		p.WriteString(" checked")
	}
	p.WriteString("> " + p.label(label) + "</label>")
}

func (p *panel) field(key, label, kind, value, attrs string) {
	p.WriteString(`<label class="field">` + p.label(label) + `<input name="` + key + `" type="` + kind + `" value="` + html.EscapeString(value) + `"`)
	if attrs != "" {
		p.WriteString(" " + attrs)
	}
	p.WriteString("></label>")
}

func (p *panel) secret(key, label string, stored bool) {
	hint := ""
	if stored {
		hint = p.label("Vide pour conserver")
	}
	p.field(key, label, "password", "", `autocomplete="new-password" placeholder="`+hint+`"`)
}

func (p *panel) choose(key, label, current string, items ...formOption) {
	p.selectField(key, label, current, false, items)
}

func (p *panel) selectField(key, label, current string, required bool, items []formOption) {
	p.WriteString(`<label class="field">` + p.label(label) + `<select name="` + key + `"`)
	if required {
		p.WriteString(" required")
	}
	p.WriteString(">")
	for _, entry := range items {
		p.WriteString(`<option value="` + html.EscapeString(entry.value) + `"`)
		if entry.value == current {
			p.WriteString(" selected")
		}
		p.WriteString(">" + p.label(entry.label) + "</option>")
	}
	p.WriteString("</select></label>")
}

func (p *panel) note(s string) { p.WriteString("<small>" + p.label(s) + "</small>") }

func (p *panel) button(action, label, glyph, attrs string) {
	p.actionButton(action, label, glyph, attrs, action == "")
}
func (p *panel) primary(action, label, glyph, attrs string) {
	p.actionButton(action, label, glyph, attrs, true)
}
func (p *panel) actionButton(action, label, glyph, attrs string, primary bool) {
	class := "btn"
	if primary {
		class += " primary"
	}
	if action == "" {
		p.WriteString(`<button class="` + class + `" type="submit"`)
	} else {
		p.WriteString(`<button type="button" class="` + class + `" data-action="` + action + `"`)
	}
	if attrs != "" {
		p.WriteString(" " + attrs)
	}
	p.WriteString(">")
	if glyph != "" {
		p.WriteString(`<svg class="icon" width="18" height="18" aria-hidden="true"><use href="/assets/icons.svg#` + glyph + `"/></svg>`)
	}
	p.WriteString(p.label(label) + "</button>")
}

func (p *panel) save() { p.button("", "Enregistrer", "Check", "") }

func (p *panel) connectionTest(label string) {
	p.WriteString(`<div id="testResult" role="status"></div><div class="actions">`)
	p.button("testConnection", label, "Radio", "")
	p.save()
	p.WriteString("</div>")
}
