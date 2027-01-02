package core

import (
	"context"
	"embed"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// French is the source language. Interface settings are independent of
// the language of editions, searches and summaries.
//
//go:embed locales/*.json
var messageFiles embed.FS

var translations = func() map[string]map[string]string {
	result := map[string]map[string]string{}
	for _, lang := range []string{"en", "es", "it", "pt"} {
		data, err := messageFiles.ReadFile("locales/" + lang + ".json")
		if err != nil {
			panic(err)
		}
		var catalog map[string]string
		if err := json.Unmarshal(data, &catalog); err != nil {
			panic(err)
		}
		result[lang] = catalog
	}
	return result
}()

func validInterfaceLanguage(language string) bool {
	return language == "fr" || translations[language] != nil
}

func interfaceText(lang, source string) string {
	if value := translations[lang][source]; value != "" {
		return value
	}
	return source
}

func (d DeploymentDefaults) interfaceDefault(config M) string {
	if lang := str(config, "language"); validInterfaceLanguage(lang) {
		return lang
	}
	return first(d.language, "fr")
}

func (a *App) canManageInstance(u user) bool {
	// Standalone instances without a community owner keep their existing administrators.
	return u.ID > 0 && u.Admin == 1 && (a.ownerID.Load() == 0 || u.ID == a.ownerID.Load())
}

func (a *App) interfaceLanguage(ctx context.Context, u user) string {
	lang, _ := a.interfacePreferences(ctx, u)
	return lang
}

// Render the opening screen in the reader's theme before the first state request.
func (a *App) interfacePreferences(ctx context.Context, u user) (string, string) {
	var lang, theme string
	if u.ID > 0 {
		if err := a.db.QueryRowContext(ctx, "SELECT ui_language,theme FROM profiles WHERE user_id=?", u.ID).Scan(&lang, &theme); err != nil {
			lang = ""
		}
		if theme != "light" && theme != "dark" {
			theme = "device"
		}
	}
	if !validInterfaceLanguage(lang) {
		lang = a.cfg.Defaults.interfaceDefault(a.config("interface"))
	}
	return lang, theme
}

func serveMessages(w http.ResponseWriter, r *http.Request) {
	lang := chi.URLParam(r, "lang")
	if translations[lang] == nil {
		http.NotFound(w, r)
		return
	}
	data, err := messageFiles.ReadFile("locales/" + lang + ".json")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}
