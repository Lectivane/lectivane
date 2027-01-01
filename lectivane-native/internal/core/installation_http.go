package core

import (
	_ "embed"
	"encoding/json"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed installation.html
var installHTML string
var installView = template.Must(template.New("installation").Funcs(template.FuncMap{"tr": interfaceText}).Parse(installHTML))

type databaseChoice struct {
	Engine, Token, Host, Port, Database, User, Password string
	TLS                                                 string
}

var serverName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,252}$`)
var dbIdentifier = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,62}$`)

func (in databaseChoice) localWithoutTLS() bool {
	return in.TLS == "local" && localPostgresHost(in.Host)
}

// Accept separate fields only. No libpq parameters or filesystem paths are taken from the browser.
func (in databaseChoice) connection() (string, error) {
	port, err := strconv.Atoi(in.Port)
	if err != nil || port < 1 || port > 65535 || (!serverName.MatchString(in.Host) && net.ParseIP(in.Host) == nil) ||
		!dbIdentifier.MatchString(in.Database) || !dbIdentifier.MatchString(in.User) ||
		in.Password == "" || len(in.Password) > 1024 || strings.ContainsAny(in.Password, "\r\n\x00") {
		return "", invalid
	}
	// Older forms never sent a TLS setting. Keep their certificate check.
	mode := "verify-full"
	if !among(in.TLS, "", "verify-full", "local") {
		return "", invalid
	}
	if in.localWithoutTLS() {
		mode = "disable"
	}
	u := url.URL{Scheme: "postgresql", Host: net.JoinHostPort(in.Host, strconv.Itoa(port)), Path: "/" + in.Database,
		User: url.UserPassword(in.User, in.Password), RawQuery: "sslmode=" + mode}
	return u.String(), nil
}

func (s *Server) install(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method == "POST" && r.URL.Path == "/api/installation" {
		logHTTP(security(http.HandlerFunc(s.chooseDatabase))).ServeHTTP(w, r)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self'; connect-src 'self'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'")
	switch r.URL.Path {
	case "/health":
		send(w, http.StatusOK, M{"ok": true, "version": s.cfg.Version, "engine": "go", "setup": true, "databaseReady": false})
	case "/", "/connexion":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		lang := first(s.cfg.Defaults.language, "fr")
		_ = installView.Execute(w, M{"Lang": lang, "Generated": s.generated, "LocalHTTP": s.localInstallHTTP(r)})
	case "/assets/mark.svg", "/assets/lora.woff2", "/assets/dm-sans.woff2", "/installation.js":
		http.FileServerFS(s.ui).ServeHTTP(w, r)
	default:
		http.NotFound(w, r)
	}
}

// A direct LAN installation needs both a local host and a local peer.
// Never infer either from proxy headers. The browser uses the same decision.
func (s *Server) localInstallHTTP(r *http.Request) bool {
	host := strings.TrimSuffix(strings.ToLower((&url.URL{Host: r.Host}).Hostname()), ".")
	ip := net.ParseIP(host)
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || ip.IsLoopback() {
		return true
	}
	local := ip.IsPrivate() || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".lan") || strings.HasSuffix(host, ".home.arpa")
	if s.cfg.Secure || !local {
		return false
	}
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	addr := net.ParseIP(peer)
	return err == nil && (addr.IsPrivate() || addr.IsLoopback())
}

func (s *Server) validInstallOrigin(r *http.Request) bool {
	u, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || u.Hostname() == "" || !strings.EqualFold(u.Host, r.Host) || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && s.localInstallHTTP(r))
}

func (s *Server) chooseDatabase(w http.ResponseWriter, r *http.Request) {
	lang := first(s.cfg.Defaults.language, "fr")
	reject := func(code int, msg string) { send(w, code, M{"error": interfaceText(lang, msg)}) }
	if !s.validInstallOrigin(r) {
		reject(403, "Utilisez HTTPS ou ouvrez Lectivane sur localhost.")
		return
	}
	var in databaseChoice
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&in) != nil || decoder.Decode(new(any)) != io.EOF || !among(in.Engine, "sqlite", "postgresql") {
		reject(400, "Vérifiez les champs de connexion.")
		return
	}
	if !s.mu.TryLock() {
		reject(409, "Installation déjà en cours. Actualisez la page.")
		return
	}
	defer s.mu.Unlock()
	if s.closed || s.active.Load() != nil {
		reject(409, "Installation déjà en cours. Actualisez la page.")
		return
	}
	if time.Now().Before(s.nextAttempt) {
		reject(429, "Veuillez patienter quelques secondes avant de réessayer.")
		return
	}
	if s.cfg.Setup == "" || !equal(digest(in.Token), digest(s.cfg.Setup)) {
		s.nextAttempt = time.Now().Add(2 * time.Second)
		reject(403, "Code d’installation incorrect.")
		return
	}
	defaults := s.cfg.Defaults
	p := privateSettings{Engine: in.Engine, GeneratedCode: s.generated}
	if in.Engine == "postgresql" {
		var err error
		p.URL, err = in.connection()
		if err == nil {
			err = defaults.setGuidedPostgres(p.URL)
		}
		if err != nil {
			reject(400, "Vérifiez les champs de connexion.")
			return
		}
	}
	if err := s.open(defaults, &p); err != nil {
		switch {
		case in.Engine == "sqlite":
			reject(503, "Impossible d’ouvrir SQLite. Vérifiez les volumes et leurs droits d’écriture.")
		case in.localWithoutTLS():
			reject(503, "Connexion locale impossible. Vérifiez l’IP privée ou le réseau Docker commun, le port et les droits du compte. Si PostgreSQL exige TLS, cochez la case.")
		default:
			reject(503, "Connexion PostgreSQL avec TLS impossible. Vérifiez le port, les droits du compte et la validité du certificat pour cet hôte.")
		}
		return
	}
	send(w, 200, M{"ok": true})
}
