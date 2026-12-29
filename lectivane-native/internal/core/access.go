package core

import (
	"context"
	_ "embed"
	"html/template"
	"math/rand/v2"
	"net/http"
)

//go:embed signin.html
var signInHTML string

var signInView = template.Must(template.New("signin").Funcs(template.FuncMap{"tr": interfaceText}).Parse(signInHTML))

//go:embed licence.html
var licenseHTML string

var licenseView = template.Must(template.New("license").Funcs(template.FuncMap{"tr": interfaceText}).Parse(licenseHTML))

// Public even when the catalogue is private. No account or library access.
func (a *App) licensePage(w http.ResponseWriter, r *http.Request) {
	lang := r.URL.Query().Get("lang")
	if !validInterfaceLanguage(lang) {
		lang = a.cfg.Defaults.interfaceDefault(nil)
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method != http.MethodHead {
		_ = licenseView.Execute(w, M{"Lang": lang, "Version": a.cfg.Version, "Source": a.cfg.Defaults.sourceURL})
	}
}

type illustration struct{ File, Title, Author string }

var illustrations []illustration

func (s *Store) loginRequired(ctx context.Context) (bool, error) {
	var required bool
	err := s.db.QueryRowContext(ctx, "SELECT require_login FROM site_access WHERE id=1").Scan(&required)
	return required, err
}

// Public access is optional only for the home page and its two anonymous reads.
// Database errors must never be treated as permission to browse.
func (a *App) canBrowse(ctx context.Context, u user) error {
	if u.ID != 0 {
		return nil
	}
	required, err := a.loginRequired(ctx)
	if err != nil {
		return err
	}
	if required {
		return unauthorized
	}
	return nil
}

func signInError(code string) string {
	switch code {
	case "denied":
		return "Session expirée ou accès refusé. Vérifiez le compte utilisé."
	case "conflict":
		return "Cette identité est déjà associée à un compte."
	case "error":
		return "Connexion OIDC impossible. Réessayez ou contactez votre administrateur."
	case "signedin", "linked":
		return "La session n’a pas été conservée. Vérifiez les cookies et la connexion HTTPS."
	}
	return ""
}

func (a *App) signIn(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	u, err := a.identity(r)
	if err != nil {
		problem(w, err)
		return
	}
	preview := u.Admin == 1 && r.URL.Query().Get("apercu") == "1"
	if u.ID != 0 && !preview && r.URL.Query().Get("reset") != "1" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	var setup bool
	if err = a.db.QueryRowContext(r.Context(), "SELECT NOT EXISTS(SELECT 1 FROM users)").Scan(&setup); err != nil {
		problem(w, err)
		return
	}
	required, err := a.loginRequired(r.Context())
	if err != nil {
		problem(w, err)
		return
	}
	c := combine(defs.OIDC, a.config("oidc"))
	data := M{"Setup": setup, "Token": setup && a.cfg.Setup != "", "Preview": preview, "Public": !required && !preview,
		"OIDC": !setup && yes(c["enabled"]), "Label": first(str(c, "label"), "Se connecter avec OpenID Connect"),
		"Version": a.cfg.Version,
		"Art":     illustrations[rand.IntN(len(illustrations))], "Illustrations": illustrations}
	lang := a.cfg.Defaults.interfaceDefault(a.config("interface"))
	data["Lang"] = lang
	data["Error"] = interfaceText(lang, signInError(r.URL.Query().Get("oidc")))
	if data["Label"] == "Se connecter avec OpenID Connect" {
		data["Label"] = interfaceText(lang, "Se connecter avec OpenID Connect")
	}
	if !setup {
		data["Plex"] = a.plexAvailable(r.Context())
		data["Providers"] = a.loginChoices(nil)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == http.MethodHead {
		return
	}
	_ = signInView.Execute(w, data)
}
