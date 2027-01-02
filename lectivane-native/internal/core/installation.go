package core

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Server exposes only the installation page until a first database is chosen.
// Once ready, all requests go directly to the regular handler.
type Server struct {
	active      atomic.Pointer[App]
	mu          sync.Mutex
	ctx         context.Context
	data, dir   string
	cfg         Config
	ui          fs.FS
	generated   bool
	closed      bool
	nextAttempt time.Time
}

func StartServer(ctx context.Context, data string, cfg Config, ui fs.FS, docker bool) (*Server, error) {
	s := &Server{ctx: ctx, data: data, cfg: cfg, ui: ui}
	if docker {
		s.dir = configRoot
		if logos, err := readConnectorLogos(s.dir); err != nil {
			slog.Warn("Ignoring invalid or unreadable /config/logos.json")
		} else {
			s.cfg.connectorLogos = logos
		}
	}
	if err := s.prepare(os.Getenv("LECTIVANE_DATABASE_ENGINE")); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if a := s.active.Load(); a != nil {
		a.Close()
		a.Store.Close()
	}
}

func (s *Server) setupCode(create bool) error {
	path := filepath.Join(s.dir, codeName)
	code, err := privateFile(path)
	if err != nil {
		return err
	}
	if create && code == nil {
		code = []byte(random()[:24] + "\n")
		if newPrivateFile(path, code) != nil {
			return errors.New("création du code privé dans /config impossible")
		}
	}
	if len(code) != 25 || code[24] != '\n' {
		return errors.New("code d’installation de /config manquant ou invalide")
	}
	s.generated = true
	s.cfg.Setup = string(code[:24])
	return nil
}

func hasFile(dir, name string) (bool, error) {
	f, err := os.Lstat(filepath.Join(dir, name))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil || !f.Mode().IsRegular() {
		return false, errVolumePair
	}
	return true, nil
}

func (s *Server) prepare(engine string) error {
	engine = strings.ToLower(strings.TrimSpace(engine))
	if !among(engine, "", "sqlite", "postgresql") {
		return errors.New("LECTIVANE_DATABASE_ENGINE doit être vide, sqlite ou postgresql")
	}
	external := s.cfg.Defaults.databaseURL != ""
	if external && engine == "sqlite" {
		return errors.New("SQLite et une URL PostgreSQL sont incompatibles")
	}
	if s.dir == "" {
		if engine == "postgresql" && !external {
			return errors.New("URL PostgreSQL requise")
		}
		return s.open(s.cfg.Defaults, nil)
	}
	p, err := loadSettings(s.dir, s.data)
	if err != nil {
		return err
	}
	sqlite, err := hasFile(s.data, "lectivane-native.sqlite")
	if err != nil {
		return err
	}
	postgres, err := hasFile(s.data, ".postgresql")
	if err != nil {
		return err
	}
	if (postgres && sqlite) || (sqlite && (external || engine == "postgresql")) || (postgres && engine == "sqlite") {
		return errVolumePair
	}
	defaults := s.cfg.Defaults
	if p != nil {
		if (engine != "" && p.Engine != engine) || (p.Engine == "sqlite" && (!sqlite || external)) || (p.Engine == "postgresql" && !postgres) {
			return errVolumePair
		}
		if p.URL != "" {
			if external {
				return errors.New("une connexion PostgreSQL est déjà enregistrée dans /config. Retirez les variables d’URL concurrentes")
			}
			if err = defaults.setGuidedPostgres(p.URL); err != nil {
				return errVolumePair
			}
		} else if p.Engine == "postgresql" && !external {
			return errors.New("rétablissez la connexion PostgreSQL fournie par Docker")
		}
		if p.GeneratedCode && s.cfg.Setup == "" {
			if err = s.setupCode(false); err != nil {
				return err
			}
		}
		return s.open(defaults, nil)
	}
	if (engine == "postgresql" || postgres) && !external {
		return errors.New("URL PostgreSQL requise, aucun repli sur SQLite")
	}
	if external {
		engine = "postgresql"
	}
	if engine == "" && !sqlite && s.cfg.OwnerPasswordFile == "" {
		if s.cfg.Setup == "" {
			return s.setupCode(true)
		}
		return nil
	}
	if engine == "" {
		engine = "sqlite"
	}
	return s.open(defaults, &privateSettings{Engine: engine})
}

func (d *DeploymentDefaults) setGuidedPostgres(raw string) error {
	dsn, err := databaseURL(func(name string) string {
		if name == "LECTIVANE_DATABASE_URL" {
			return raw
		}
		return ""
	})
	if err != nil {
		return err
	}
	d.databaseURL = dsn
	d.guidedPostgres = true
	return nil
}

func (s *Server) open(defaults DeploymentDefaults, p *privateSettings) error {
	store, err := OpenWithDefaults(s.ctx, s.data, defaults)
	if err != nil {
		return err
	}
	if p != nil {
		if err = saveSettings(s.dir, s.data, *p); err != nil {
			store.Close()
			return err
		}
	}
	cfg := s.cfg
	cfg.Defaults = defaults
	app, err := Start(s.ctx, store, cfg, s.ui)
	if err != nil {
		store.Close()
		return err
	}
	s.cfg.Defaults.databaseURL = ""
	s.active.Store(app)
	engine := "sqlite"
	if defaults.databaseURL != "" {
		engine = "postgresql"
	}
	slog.Info("Database ready", "engine", engine)
	return nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if a := s.active.Load(); a != nil {
		a.ServeHTTP(w, r)
		return
	}
	s.install(w, r)
}
