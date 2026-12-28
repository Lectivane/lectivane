package core

import (
	"html"
	"net"
	"strings"
)

// These actions are distinct from the main interface actions. They remain
// scoped to the current authentication dialog and its CSRF-protected requests.
func (p *panel) factorButton(id, label, glyph, class string) {
	p.WriteString(`<button type="button" class="btn ` + class + `" data-factor="` + html.EscapeString(id) + `">`)
	p.glyph(glyph, 17)
	p.WriteString(p.label(label) + "</button>")
}

func (p *panel) factorSubmit(label string) {
	p.WriteString(`<button type="submit" class="btn primary">` + p.label(label) + "</button></form>")
	p.factorButton("back", "Annuler", "X", "")
}

func (p *panel) factorSetup(secret string) M {
	p.paragraph("Scannez ce QR code dans votre application, puis saisissez le code à six chiffres.")
	p.WriteString(`<img class="factorQR" src="/api/security/qr" alt="QR code"><details><summary>` + p.label("Saisie manuelle") + "</summary><code>" + html.EscapeString(secret) + "</code></details><form>")
	p.field("code", "Code à six chiffres", "text", "", `inputmode="numeric" pattern="[0-9]{6}" autocomplete="one-time-code" required`)
	p.factorSubmit("Activer")
	return M{"html": p.String()}
}

func (p *panel) factorRecovery(codes []string) M {
	p.paragraph("Conservez ces codes dans un endroit sûr. Chaque code fonctionne une seule fois. Cette liste ne sera plus affichée.")
	p.WriteString(`<div class="factorCodes">`)
	for _, code := range codes {
		p.WriteString("<code>" + html.EscapeString(code) + "</code>")
	}
	p.WriteString("</div>")
	p.factorButton("copy", "Copier les codes", "Copy", "")
	p.factorButton("back", "J’ai conservé mes codes", "Check", "primary")
	return M{"html": p.String()}
}

func (p *panel) factorRegister() string {
	p.WriteString("<form>")
	p.field("label", "Nom de la clé", "text", "", `maxlength="64" required pattern=".*\S.*" autocomplete="off" placeholder="`+p.label("Ex. PC du bureau · Windows Hello")+`" aria-describedby="passkeyHint"`)
	p.WriteString(`<small id="passkeyHint">` + p.label("Ce nom vous aide à reconnaître votre appareil. Vous confirmerez ensuite sur celui-ci.") + "</small>")
	p.factorSubmit("Enregistrer la clé")
	return p.String()
}

func (p *panel) factorCheck(status M, supportsKeys bool) string {
	if supportsKeys && yes(status["passkey"]) {
		p.factorButton("key", "Utiliser une clé d’accès", "KeyRound", "")
	}
	p.WriteString("<form>")
	if yes(status["active"]) {
		label := "Code de secours"
		if yes(status["totp"]) {
			label = "Code de l’application ou code de secours"
		}
		p.field("code", label, "text", "", `autocomplete="one-time-code" maxlength="24" required`)
	} else if !yes(status["external"]) {
		p.field("password", "Mot de passe actuel", "password", "", `autocomplete="current-password" required`)
	}
	p.factorSubmit("Confirmer")
	return p.String()
}

// Consume the existing status snapshot after the transaction has committed.
// Client capabilities affect presentation only, never the authorization checks.
func (p *panel) factorStatus(status M, supportsKeys bool, host string) M {
	keys, _ := status["keys"].([]M)
	active, otp := yes(status["active"]), yes(status["totp"])
	if active {
		p.paragraph("Après votre connexion, confirmez votre identité avec une méthode ou un code de secours.")
	} else {
		p.paragraph("Ajoutez une deuxième vérification à la connexion de votre compte Lectivane.")
	}
	p.WriteString("<h3>" + p.label("Application d’authentification") + "</h3>")
	if otp {
		p.factorButton("remove-totp", "Retirer l’application", "X", "")
	} else {
		p.factorButton("totp", "Configurer les codes à six chiffres", "ShieldCheck", "")
	}
	p.WriteString("<h3>" + p.label("Clés d’accès") + "</h3>")
	for _, key := range keys {
		p.WriteString(`<div class="factorKey"><div><strong>` + html.EscapeString(str(key, "label")) + "</strong><small>" + html.EscapeString(str(key, "rp")) + "</small></div>")
		p.factorButton("key:"+str(key, "id"), "Retirer", "X", "compact")
		p.WriteString("</div>")
	}
	check := panel{lang: p.lang}
	out := M{"confirm": check.factorCheck(status, supportsKeys)}
	if !yes(status["web"]) || !supportsKeys {
		p.WriteString("<small>" + p.label("Utilisez un navigateur récent et le domaine HTTPS configuré dans Lectivane ou localhost sur ce PC."))
		if name, port, err := net.SplitHostPort(host); err == nil && name == "127.0.0.1" && number(port) > 0 && number(port) <= 65535 && strings.Trim(port, "0123456789") == "" {
			p.WriteString(` <a href="http://localhost:` + port + `/connexion">localhost:` + port + "</a>")
		}
		p.WriteString("</small>")
	} else if len(keys) < 5 {
		p.factorButton("register", "Ajouter une clé d’accès", "KeyRound", "")
		register := panel{lang: p.lang}
		out["register"] = register.factorRegister()
	}
	if active {
		p.WriteString("<h3>" + p.label("Codes de secours") + " · " + text(number(status["codes"])) + "</h3>")
		p.factorButton("renew", "Renouveler les codes", "RefreshCw", "")
	}
	out["html"] = p.String()
	remove := "Confirmez le retrait de cette méthode."
	if otp && len(keys) == 0 || !otp && len(keys) == 1 {
		remove = "Retirer cette méthode désactivera la double authentification et invalidera vos codes de secours."
	}
	explain := func(message string) string {
		return "<p>" + p.label(message) + " " + p.label("Les autres sessions seront fermées.") + "</p>"
	}
	out["remove"] = explain(remove)
	out["renew"] = explain("Les anciens codes de secours ne fonctionneront plus.")
	out["add"] = explain("Confirmez votre identité pour ajouter cette méthode.")
	return out
}
