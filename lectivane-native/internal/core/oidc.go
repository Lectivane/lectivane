package core

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type flow struct {
	binding, verifier, nonce, fingerprint, local string
	until                                        int64
	oauth                                        *oauth2.Config
	provider                                     *oidc.Provider
}

func secureIssuer(s string) bool {
	v, e := webURL(s)
	return e == nil && (v.Scheme == "https" || among(v.Hostname(), "127.0.0.1", "localhost", "::1"))
}
func (a *App) oidcProvider(ctx context.Context, c M) (*oidc.Provider, *oauth2.Config, error) {
	iss := str(c, "issuer")
	base := str(c, "base")
	if !secureIssuer(iss) || !secureIssuer(base) || str(c, "clientId") == "" {
		return nil, nil, bad("Indiquez l’émetteur, l’adresse publique HTTPS et l’identifiant du client.")
	}
	p, err := oidc.NewProvider(oidc.ClientContext(ctx, a.client), iss)
	problem := fail{422, "Découverte OIDC impossible. Vérifiez le certificat, les adresses et la prise en charge de PKCE S256."}
	if err != nil {
		return nil, nil, problem
	}
	var meta struct {
		Methods []string `json:"code_challenge_methods_supported"`
		Keys    string   `json:"jwks_uri"`
	}
	ep := p.Endpoint()
	if p.Claims(&meta) != nil || len(meta.Methods) > 0 && !slices.Contains(meta.Methods, "S256") || !secureIssuer(ep.AuthURL) || !secureIssuer(ep.TokenURL) || !secureIssuer(meta.Keys) {
		return nil, nil, problem
	}
	ep.AuthStyle = oauth2.AuthStyleInHeader
	if c["method"] != "basic" {
		ep.AuthStyle = oauth2.AuthStyleInParams
	}
	scopes := strings.Fields(str(c, "scopes"))
	if !slices.Contains(scopes, oidc.ScopeOpenID) {
		scopes = append(scopes, oidc.ScopeOpenID)
	}
	cfg := &oauth2.Config{ClientID: str(c, "clientId"), ClientSecret: str(c, "secret"), RedirectURL: base + "/api/oidc/callback", Endpoint: ep, Scopes: scopes}
	return p, cfg, nil
}
func (a *App) configureOIDC(ctx context.Context, b M) (any, error) {
	c := combine(defs.OIDC, M{"enabled": yes(b["enabled"]), "autoCreate": yes(b["autoCreate"])})
	for _, k := range []string{"issuer", "base", "clientId", "label", "scopes", "method", "requiredGroup", "adminGroup"} {
		c[k] = first(limit(b[k], 1000), str(c, k))
	}
	if !among(str(c, "method"), "basic", "post", "none") {
		return nil, invalid
	}
	for _, k := range []string{"issuer", "base"} {
		if str(c, k) != "" {
			v, e := baseURL(str(c, k), false)
			if e != nil {
				return nil, e
			}
			c[k] = v
		}
	}
	c["secret"] = ""
	if c["method"] != "none" {
		c["secret"] = secret(c, b, a.config("oidc"), "secret", "issuer", "clientId")
	}
	if yes(c["enabled"]) || yes(b["test"]) {
		if c["method"] != "none" && str(c, "secret") == "" {
			return nil, bad("Renseignez le secret de ce client.")
		}
		if _, _, e := a.oidcProvider(ctx, c); e != nil {
			return nil, e
		}
	}
	if yes(b["test"]) {
		return M{"message": "Découverte OIDC réussie. La connexion vérifiera le client et les droits."}, nil
	}
	err := a.write(ctx, func(tx *sql.Tx) error {
		if _, e := tx.Exec("INSERT OR REPLACE INTO services(id,config) VALUES('oidc',?)", encoded(c)); e != nil {
			return e
		}
		_, e := tx.Exec("DELETE FROM sessions WHERE token IN (SELECT token FROM oidc_sessions);UPDATE users SET admin=0 WHERE id IN (SELECT user_id FROM oidc_identities WHERE managed=1)")
		return e
	})
	a.lock.Lock()
	clear(a.flows)
	a.lock.Unlock()
	return nil, err
}
func (a *App) unlink(ctx context.Context, u user, pw string) error {
	if e := a.localProof(ctx, u, pw); e != nil {
		return e
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		if _, e := tx.Exec("DELETE FROM oidc_identities WHERE user_id=? AND managed=0", u.ID); e != nil {
			return e
		}
		_, e := tx.Exec("DELETE FROM sessions WHERE user_id=? AND token IN (SELECT token FROM oidc_sessions)", u.ID)
		return e
	})
}

const flowCookie = cookie + "_oidc"

func (a *App) bind(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: flowCookie, Value: value, Path: "/api/oidc", MaxAge: age, Secure: a.cfg.Secure, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}
func (a *App) startOIDC(w http.ResponseWriter, r *http.Request, u user, b M) (any, error) {
	ctx := r.Context()
	c := a.config("oidc")
	if !yes(c["enabled"]) || u.Proxy || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != c["base"] {
		return nil, forbidden
	}
	var local string
	if yes(b["link"]) {
		if e := a.localProof(ctx, u, str(b, "password")); e != nil {
			return nil, e
		}
		if u.Managed != nil {
			return nil, conflict("Compte déjà associé.")
		}
		local = token(r)
	} else if u.ID != 0 {
		return nil, forbidden
	}
	p, cfg, err := a.oidcProvider(ctx, c)
	if err != nil {
		return nil, err
	}
	state, key := random(), random()
	f := flow{provider: p, oauth: cfg, fingerprint: digest(encoded(c)), verifier: oauth2.GenerateVerifier(), nonce: random(), binding: digest(key), local: local, until: now() + 600000}
	a.lock.Lock()
	defer a.lock.Unlock()
	if len(a.flows) >= 500 {
		return nil, slowDown
	}
	a.flows[state] = f
	a.bind(w, key, 600)
	return M{"url": cfg.AuthCodeURL(state, oauth2.S256ChallengeOption(f.verifier), oidc.Nonce(f.nonce))}, nil
}
func (a *App) loginOIDC(w http.ResponseWriter, r *http.Request, u user) string {
	q := r.URL.Query()
	state := q.Get("state")
	bind, e := r.Cookie(flowCookie)
	if e != nil || state == "" {
		return "error"
	}
	a.lock.Lock()
	f, ok := a.flows[state]
	if ok && equal(f.binding, digest(bind.Value)) {
		delete(a.flows, state)
	} else {
		ok = false
	}
	a.lock.Unlock()
	if !ok {
		return "denied"
	}
	a.bind(w, "", -1)
	c := a.config("oidc")
	if f.until <= now() || f.fingerprint != digest(encoded(c)) || q.Get("code") == "" || u.Proxy || u.OIDC != 0 || f.local == "" && u.ID != 0 || f.local != "" && (u.ID == 0 || !equal(f.local, token(r))) {
		return "denied"
	}
	ctx := oidc.ClientContext(r.Context(), a.client)
	tok, err := f.oauth.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(f.verifier))
	if err != nil {
		return "error"
	}
	raw, _ := tok.Extra("id_token").(string)
	idToken, err := f.provider.Verifier(&oidc.Config{ClientID: f.oauth.ClientID}).Verify(ctx, raw)
	if err != nil || !equal(idToken.Nonce, f.nonce) || idToken.Subject == "" || len(idToken.Subject) > 255 || idToken.Issuer != str(c, "issuer") {
		return "denied"
	}
	var claims M
	if idToken.Claims(&claims) != nil {
		return "error"
	}
	if azp := str(claims, "azp"); (len(idToken.Audience) > 1 || azp != "") && azp != f.oauth.ClientID {
		return "denied"
	}
	groups := stringsOf(claims["groups"])
	if g := str(claims, "groups"); g != "" {
		groups = append(groups, g)
	}
	admin := str(c, "adminGroup") != "" && slices.Contains(groups, str(c, "adminGroup"))
	iss, sub := idToken.Issuer, idToken.Subject
	if g := str(c, "requiredGroup"); g != "" && !slices.Contains(groups, g) {
		_ = a.write(ctx, func(tx *sql.Tx) error {
			if _, e := tx.Exec("UPDATE users SET admin=0 WHERE id IN (SELECT user_id FROM oidc_identities WHERE issuer=? AND subject=? AND managed=1)", iss, sub); e != nil {
				return e
			}
			_, e := tx.Exec("DELETE FROM sessions WHERE token IN (SELECT token FROM oidc_sessions) AND user_id IN (SELECT user_id FROM oidc_identities WHERE issuer=? AND subject=?)", iss, sub)
			return e
		})
		return "denied"
	}
	key := random()
	var pending bool
	err = a.write(ctx, func(tx *sql.Tx) error {
		var config string
		if tx.QueryRow("SELECT config FROM services WHERE id='oidc'").Scan(&config) != nil || f.fingerprint != digest(config) || f.until <= now() {
			return forbidden
		}
		var uid int64
		var enabled, managed, wasAdmin bool
		e := tx.QueryRow("SELECT u.id,u.enabled,i.managed,u.admin FROM users u JOIN oidc_identities i ON i.user_id=u.id WHERE i.issuer=? AND i.subject=?", iss, sub).Scan(&uid, &enabled, &managed, &wasAdmin)
		if f.local != "" {
			var localUser int64
			if tx.QueryRow("SELECT user_id FROM sessions WHERE token=? AND expires>?", f.local, now()).Scan(&localUser) != nil || localUser != u.ID {
				return forbidden
			}
			if _, err := tx.Exec("INSERT INTO oidc_identities VALUES(?,?,?,0)", iss, sub, u.ID); err != nil {
				return conflict("Identité déjà liée.")
			}
			return nil
		}
		if errors.Is(e, sql.ErrNoRows) {
			if !yes(c["autoCreate"]) {
				return forbidden
			}
			name := strings.TrimSpace(regexp.MustCompile(`[^\p{L}\d._@ -]`).ReplaceAllString(limit(first(str(claims, "preferred_username"), str(claims, "name"), "Lecteur"), 36), ""))
			var exists bool
			_ = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE name=?)", name).Scan(&exists)
			if exists || !accountPattern.MatchString(name) {
				name = first(name, "Lecteur") + "-" + random()[:8]
			}
			result, e := tx.Exec(insertAccount, name, "!oidc", admin)
			if e != nil {
				return e
			}
			uid, _ = result.LastInsertId()
			if _, e = tx.Exec("INSERT INTO oidc_identities VALUES(?,?,?,1)", iss, sub, uid); e != nil {
				return e
			}
		} else if e != nil || !enabled {
			return forbidden
		} else if managed && wasAdmin != admin {
			if _, e = tx.Exec("UPDATE users SET admin=? WHERE id=?", admin, uid); e != nil {
				return e
			}
			if _, e = tx.Exec("DELETE FROM sessions WHERE user_id=?", uid); e != nil {
				return e
			}
		}
		pending, e = startLogin(tx, uid, key, week, false, true)
		return e
	})
	if err == forbidden {
		return "denied"
	}
	if err != nil {
		return "conflict"
	}
	a.notify("refresh")
	if f.local != "" {
		return "linked"
	}
	a.loginCookie(w, key, false, pending)
	if pending {
		return "mfa"
	}
	return "signedin"
}
