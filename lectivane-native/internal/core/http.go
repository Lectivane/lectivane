package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type Config struct {
	connectorLogos                   map[string][]byte
	Defaults                         DeploymentDefaults
	Setup, Proxy, Version, Downloads string
	Owner, OwnerPasswordFile         string
	Offline                          bool
	Secure                           bool
}
type limitBucket struct {
	until    time.Time
	attempts int
}
type App struct {
	*Store
	cfg Config
	*runtimeState
	hashSlots     chan struct{}
	recoverySlots chan struct{}
	mu            sync.Mutex
	limits        map[string]limitBucket
	ownerID       atomic.Int64
	setupMu       sync.RWMutex
	communityMu   sync.Mutex
	copyJobs      sync.Map
	reviews       reviewQueue
}
type fail struct {
	code int
	msg  string
}

func (f fail) Error() string { return f.msg }

var (
	invalid      = fail{400, "Vérifiez les données du formulaire."}
	forbidden    = fail{403, "Accès interdit."}
	unauthorized = fail{401, "Connectez-vous pour continuer."}
)

type input struct {
	AvatarChoice                                                      *string `json:"avatarChoice"`
	Photo                                                             string  `json:"photo"`
	UseDisplayForLogin                                                bool    `json:"useDisplayForLogin"`
	SearchConfirmed                                                   bool    `json:"searchConfirmed"`
	DeferChoice                                                       bool    `json:"deferChoice"`
	seriesGenre                                                       string
	LoginProvider, Category                                           string
	Address                                                           *string
	Device                                                            *string
	Automatic                                                         bool
	MailAddress                                                       string
	BookRule, AudioRule, MangaRule, BDRule                            string
	Mail                                                              *bool      `json:"mail"`
	Choice                                                            *selection `json:"-"`
	ID, Name, Password, Token, Current, Language, Note, Title, Author string
	Admin, Remove, SessionOnly                                        bool
	ManagerQuota                                                      *int  `json:"managerQuota"`
	DirectLibraryAdd                                                  *bool `json:"directLibraryAdd"`
	profile
}

func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	if b, ok := v.([]byte); ok {
		_, _ = w.Write(b)
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}
func problem(w http.ResponseWriter, err error) {
	// Browsers cancel pending state and activity reads on navigation.
	if errors.Is(err, context.Canceled) {
		send(w, http.StatusRequestTimeout, map[string]string{"error": "Requête interrompue."})
		return
	}
	var f fail
	if !errors.As(err, &f) {
		slog.Error("Internal error", "type", errorKind(err))
		f = fail{500, "Erreur du serveur Lectivane."}
	}
	send(w, f.code, map[string]string{"error": f.msg})
}
func security(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; frame-ancestors 'none'; object-src 'none'; form-action 'self'; img-src 'self' https://covers.openlibrary.org https://*.mzstatic.com https://books.google.com https://books.googleusercontent.com https://www.gutenberg.org https://gutenberg.org https://archive.org https://*.archive.org https://librivox.org https://assets.hardcover.app https://uploads.mangadex.org https://s4.anilist.co https://s.anilist.co https://cdn.myanimelist.net https://comicvine.gamespot.com https://comicvine1.cbsistatic.com; style-src 'self' 'unsafe-inline'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.Contains(r.URL.Path, "\\") || path.Clean(r.URL.Path) != r.URL.Path || r.URL.RawPath != "" {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/kobo/") {
			// The reader has its own token. Never use web sessions on device routes.
			if r.Header.Get("Origin") != "" {
				problem(w, forbidden)
				return
			}
		} else if r.Method == "POST" {
			if h := r.Header.Get("Origin"); h != "" {
				src, err := url.Parse(h)
				if err != nil || !strings.EqualFold(src.Host, r.Host) || (src.Scheme != "https" && src.Scheme != "http") {
					problem(w, forbidden)
					return
				}
			}
			content := "application/json"
			if r.URL.Path == "/api/deposits/upload" {
				content = "application/octet-stream"
			}
			if (r.URL.Path != "/mcp" && r.Header.Get("X-Lectivane") != "1") || strings.Split(r.Header.Get("Content-Type"), ";")[0] != content {
				problem(w, forbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// A filtered distribution embeds a local SVG fallback next to each missing
// connector icon. All views use the same URL, including the sign-in page.
func (cfg Config) serveConnectorLogo(w http.ResponseWriter, r *http.Request, assets fs.FS, name string) bool {
	if !strings.HasPrefix(name, "assets/logos/") || !fs.ValidPath(name) {
		return false
	}
	file := strings.TrimPrefix(name, "assets/logos/")
	if strings.Contains(file, "/") || !among(path.Ext(file), ".svg", ".png", ".jpg", ".ico") {
		return false
	}
	content, ok := cfg.connectorLogos[file]
	if !ok {
		var err error
		content, err = fs.ReadFile(assets, name+".svg")
		if err != nil {
			return false
		}
		file += ".svg"
	}
	if strings.HasSuffix(file, ".svg") {
		w.Header().Set("Content-Type", "image/svg+xml")
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	http.ServeContent(w, r, file, time.Time{}, bytes.NewReader(content))
	return true
}

func (a *App) routes(assets fs.FS) http.Handler {
	cfg := a.cfg
	router := chi.NewRouter()
	router.Use(middleware.RequestID, logHTTP, security)
	router.HandleFunc("/kobo/{token}/*", a.koboDevice)
	router.Post("/mcp", a.mcp)
	router.Get("/mcp", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
	})
	router.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if a.db.PingContext(ctx) != nil {
			problem(w, fail{503, "Service indisponible."})
			return
		}
		send(w, 200, map[string]any{"ok": true, "version": cfg.Version, "engine": "go"})
	})
	router.Get(peerPath+"catalog", a.servePeer)
	router.Get(peerPath+"{kind}/{ref}", a.servePeer)
	router.Get("/api/state", func(w http.ResponseWriter, r *http.Request) {
		if err := a.state(w, r); err != nil {
			problem(w, err)
		}
	})
	router.Get("/locales/{lang}.json", serveMessages)
	router.Post("/api/security/{action}", a.securityAction)
	router.Get("/api/security/qr", a.setupQR)
	for _, op := range []string{"setup", "login", "password/forgot", "password/reset", "users", "logout", "profile", "rename", "theme", "activity/read", "favorites", "library", "requests"} {
		router.Post("/api/"+op, func(w http.ResponseWriter, r *http.Request) {
			if err := a.post(w, r, op); err != nil {
				problem(w, err)
			}
		})
	}
	router.Post("/api/deposits/upload", a.uploadDeposit)
	router.Get("/api/deposits/cover/{id}", a.depositCover)
	router.HandleFunc("/api/*", a.extra)
	router.Post("/api/highlights", a.uploadHighlight)
	router.Get("/api/highlights/{hash}", a.background)
	router.Get("/connexion", a.signIn)
	router.Head("/connexion", a.signIn)
	router.Get("/licence", a.licensePage)
	router.Head("/licence", a.licensePage)
	static := http.FileServer(http.FS(assets))
	var index *template.Template
	if assets != nil {
		if page, err := fs.ReadFile(assets, "index.html"); err == nil {
			index = template.Must(template.New("index").Funcs(template.FuncMap{"tr": interfaceText}).Parse(string(page)))
		}
	}
	files := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Cache-Control", "private, no-store")
			u, err := a.identity(r)
			if err == nil {
				err = a.canBrowse(r.Context(), u)
			}
			if errors.Is(err, unauthorized) {
				target := "/connexion"
				if code := r.URL.Query().Get("oidc"); signInError(code) != "" {
					target += "?oidc=" + url.QueryEscape(code)
				}
				http.Redirect(w, r, target, http.StatusSeeOther)
				return
			}
			if err != nil {
				problem(w, err)
				return
			}
			if index == nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if r.Method != http.MethodHead {
				lang, theme := a.interfacePreferences(r.Context(), u)
				_ = index.Execute(w, M{"Lang": lang, "Theme": theme})
			}
			return
		}
		if r.URL.Path != "/" {
			name := strings.TrimPrefix(r.URL.Path, "/")
			info, err := fs.Stat(assets, name)
			if errors.Is(err, fs.ErrNotExist) && cfg.serveConnectorLogo(w, r, assets, name) {
				return
			}
			if err != nil || info.IsDir() {
				http.NotFound(w, r)
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=86400")
		} else if w.Header().Get("Cache-Control") == "" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if strings.HasSuffix(r.URL.Path, ".mjs") {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		}
		static.ServeHTTP(w, r)
	}
	router.Get("/*", files)
	router.Head("/*", files)
	return router
}
func (a *App) state(w http.ResponseWriter, r *http.Request) error {
	u, err := a.identity(r)
	if err != nil {
		return err
	}
	if err := a.canBrowse(r.Context(), u); err != nil {
		return err
	}
	query := r.URL.Query()
	lazyDirectory := query.Get("forms") == "lazy" && query.Get("directory") == "lazy"
	active := number(query.Get("activeAccount"))
	var pendingVersion *string
	if query.Has("pendingVersion") {
		known := query.Get("pendingVersion")
		pendingVersion = &known
	}
	root, err := a.snapshot(r.Context(), u, query.Get("lang"), lazyDirectory, active, query.Get("imports") == "lazy", query.Get("issues") == "brief", query.Get("tasks"), pendingVersion)
	if err != nil {
		return err
	}
	if u.ID == 0 {
		if query.Has("homeVersion") {
			addHomeView(root, u, str(root, "defaultInterfaceLanguage"), query.Get("homeVersion"))
		}
		if query.Has("menuVersion") {
			addNavigationMenu(root, u, profile{}, str(root, "defaultInterfaceLanguage"), query.Get("menuVersion"))
		}
		send(w, 200, root)
		return nil
	}
	pfs, err := a.preferences(r.Context(), u)
	if err != nil {
		return err
	}
	var archives archiveView
	if query.Has("archiveVersion") {
		archives = archiveView{known: query.Get("archiveVersion"), root: root}
	}
	version, lib, err := a.libraryView(r.Context(), u.ID, query.Get("libraryVersion"), archives)
	if err != nil {
		return err
	}
	root["profile"] = pfs
	a.accountActions(u, root)
	requests, _ := root["requests"].([]M)
	issues, _ := root["issues"].([]M)
	deliveries, _ := obj(root["community"])["deliveries"].([]M)
	root["requestActivity"] = requestActivity(requests, pfs.Seen)
	inbox := inboxActivity(issues, deliveries, pfs.Seen)
	lang := str(root, "defaultInterfaceLanguage")
	if pfs.InterfaceLanguage != nil && *pfs.InterfaceLanguage != "" {
		lang = *pfs.InterfaceLanguage
	}
	if query.Get("tasks") == "" {
		root["deliveryLabels"] = deliveryLabels(requests, lang)
	}
	if query.Get("policy") == "display" {
		root["policy"] = requestPolicyView(obj(obj(root["policy"])["rules"]), yes(root["requestOnly"]), lang)
	}
	if u.Role == "owner" || u.Role == "manager" {
		reviews, err := a.confirmationInbox(r.Context(), u, lang)
		if err != nil {
			return err
		}
		for _, row := range reviews {
			inbox.add(number(row["updated"]))
		}
		if len(reviews) > 0 {
			root["confirmations"] = reviews
		}
	}
	root["inboxActivity"] = inbox
	if query.Has("menuVersion") {
		addNavigationMenu(root, u, pfs, lang, query.Get("menuVersion"))
	}
	if query.Get("forms") == "lazy" {
		deferFormFields(root)
		if u.Admin == 1 && !lazyDirectory {
			addDirectorySources(root, lang)
		}
	}
	if query.Has("guideVersion") || query.Has("overviewVersion") || query.Has("connectorVersion") || query.Has("communityVersion") {
		if query.Has("guideVersion") {
			if err := addConnectionGuides(root, u, lang, query.Get("guideVersion"), query.Get("guides") == "inline"); err != nil {
				return err
			}
		}
		if query.Has("overviewVersion") {
			addOwnerOverview(root, u, lang, query.Get("overviewVersion"))
		}
		if query.Has("communityVersion") && query.Get("forms") == "lazy" {
			if lazyDirectory && u.Role == "owner" && query.Get("communityVersion") != "brief" {
				var eligible bool
				if err := a.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM users u WHERE `+localReader+` AND u.enabled AND u.id<>?)`, u.ID).Scan(&eligible); err != nil {
					return err
				}
				root["canPromote"] = eligible
			}
			addCommunityView(root, u, lang, query.Get("communityVersion"))
			delete(root, "canPromote")
			if query.Get("team") == "dialogs" {
				c := obj(root["community"])
				delete(c, "reviews")
				delete(c, "fileReviews")
				delete(c, "plexRequests")
			}
		}
		if query.Has("connectorVersion") && query.Get("forms") == "lazy" {
			known := query.Get("connectorVersion")
			if query.Get("connectors") == "cards" {
				if err := addConnectorCards(root, u, lang, known); err != nil {
					return err
				}
			} else {
				addConnectorView(root, u, lang, known)
			}
		}
	}
	if u.Admin == 1 && lazyDirectory {
		deferDirectory(root, active)
	}
	root["libraryVersion"] = version
	// Physical copies can change even when the catalogue is cached.
	root["localCopies"], err = a.localCopies(r.Context())
	if err != nil {
		return err
	}
	if err := a.libraryVolumeView(r.Context(), u.ID, version, query.Get("volumeVersion"), root, query.Get("tasks") == ""); err != nil {
		return err
	}
	if err := a.taskPage(r.Context(), u, query, lang, root); err != nil {
		return err
	}
	// Menus and the admin overview use the presence of discovery to
	// offer its settings, even if the client already has this selection.
	if query.Has("homeVersion") {
		addHomeView(root, u, lang, query.Get("homeVersion"))
	}
	delete(root, "library")
	if len(lib) == 0 {
		send(w, 200, root)
		return nil
	}
	// The large, already-encoded inventory is streamed without a second encoding or copy.
	small, err := json.Marshal(root)
	if err != nil {
		return err
	}
	small = append(small[:len(small)-1], `,"library":`...)
	send(w, 200, small)
	if _, err = w.Write(lib); err == nil {
		_, _ = w.Write([]byte("}"))
	}
	return nil
}
func (a *App) allow(r *http.Request) bool {
	return a.rate(r, "login", 12, 2*time.Minute)
}
func (a *App) rate(r *http.Request, key string, attempts int, window time.Duration) bool {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip += ":" + key
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if len(a.limits) > 1024 {
		for k, v := range a.limits {
			if now.After(v.until) {
				delete(a.limits, k)
			}
		}
	}
	bucket := a.limits[ip]
	if bucket.until.Before(now) {
		bucket = limitBucket{until: now.Add(window)}
	}
	bucket.attempts++
	a.limits[ip] = bucket
	return bucket.attempts <= attempts
}
func (a *App) post(w http.ResponseWriter, r *http.Request, op string) error {
	maxBody := int64(24000)
	if op == "profile" {
		maxBody += 88 << 10 // A single, base64-encoded JPEG thumbnail.
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		return fail{413, "Requête trop volumineuse."}
	}
	var in input
	if json.Unmarshal(raw, &in) != nil || !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		return invalid
	}
	if op == "password/forgot" {
		if !a.rate(r, "forgot", 5, 15*time.Minute) {
			return fail{429, "Trop de demandes. Réessayez dans 15 minutes."}
		}
		a.requestRecovery(strings.TrimSpace(in.Name))
		send(w, http.StatusAccepted, M{"ok": true})
		return nil
	}
	u, err := a.identity(r)
	if err != nil {
		return err
	}
	if !among(op, "setup", "login", "password/reset") && u.ID == 0 {
		return unauthorized
	}
	if among(op, "login", "password/reset", "setup", "users", "rename") || op == "profile" && in.UseDisplayForLogin {
		if op != "users" && !a.allow(r) {
			return fail{429, "Trop de tentatives. Réessayez dans deux minutes."}
		}
		select {
		case a.hashSlots <- struct{}{}:
			defer func() { <-a.hashSlots }()
		default:
			return fail{429, "Trop de connexions simultanées."}
		}
	}
	ctx := r.Context()
	switch op {
	case "password/reset":
		if u.Proxy || in.LoginProvider != "" {
			return forbidden
		}
		err = a.completePasswordReset(ctx, in)
	case "setup", "login", "users":
		// Only the new form opts into routing. Empty provider still means a
		// strictly local login for existing clients and password resets.
		var target loginBinding
		auto := op == "login" && in.LoginProvider == "auto"
		if auto {
			in.LoginProvider = ""
			if !strings.HasPrefix(in.Password, resetPrefix) {
				target, err = a.resolveLogin(ctx, strings.TrimSpace(in.Name))
				if err != nil {
					return err
				}
				in.LoginProvider = target.provider
			}
		}
		if auto && target.provider != "" {
			err = a.boundLibraryLogin(ctx, w, u, in, &target)
			var refusal fail
			if errors.As(err, &refusal) && (refusal.code == 401 || refusal.code == 403) {
				return loginDenied
			}
		} else if op == "login" && in.LoginProvider != "" {
			err = a.libraryLogin(ctx, w, u, in)
		} else {
			if op == "login" && !u.Proxy && strings.HasPrefix(in.Password, resetPrefix) {
				valid, e := a.validReset(ctx, in.Name, in.Password)
				if e != nil {
					return e
				}
				if valid {
					send(w, 200, M{"changeRequired": true})
					return nil
				}
			}
			err = a.account(ctx, w, u, op, in)
		}
	case "logout":
		if u.Proxy {
			return forbidden
		}
		if _, err = a.writer.ExecContext(ctx, "DELETE FROM sessions WHERE token=?", token(r)); err == nil {
			a.session(w, "", false)
		}
	case "profile", "rename", "theme", "activity/read":
		err = a.saveProfile(ctx, u, token(r), in, op)
	case "favorites", "library", "requests":
		if in.ID == "" {
			if op != "requests" {
				return invalid
			}
			if !in.SearchConfirmed {
				return bad("Confirmez que vous avez cherché ce titre dans la bibliothèque et les fichiers à télécharger.")
			}
			book := M{"title": limit(in.Title, 300), "author": limit(in.Author, 250), "provider": "Saisie manuelle", "preferred": "book", "formats": []string{"book", "audio"}}
			if str(book, "title") == "" || str(book, "author") == "" {
				return invalid
			}
			in.ID = "manual:" + digest(workKey(book))
			book["id"] = in.ID
			if e := a.saveBooks(ctx, []M{book}); e != nil {
				return e
			}
		}
		err = a.changeBook(ctx, u, op, in)
	default:
		return invalid
	}
	if err != nil {
		return err
	}
	if among(op, "favorites", "theme", "activity/read") {
		a.refreshAccount(u.ID)
	} else if op != "login" {
		a.notify("refresh")
	}
	if op == "requests" {
		a.wake()
	}
	send(w, 200, M{"ok": true, "mfa": w.Header().Get("X-Lectivane-MFA") == "required"})
	return nil
}
