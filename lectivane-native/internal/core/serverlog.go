package core

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

// Log only fixed event names and allowlisted fields. No body, request URI,
// headers, account, remote address or raw error text goes to these handlers.
func OpenServerLog(console io.Writer, level, dir string) (*slog.Logger, func(), error) {
	closeLog := func() {}
	options := &slog.HandlerOptions{}
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "off":
		return slog.New(slog.DiscardHandler), closeLog, nil
	case "debug":
		options.Level = slog.LevelDebug
	case "", "info":
	case "warn":
		options.Level = slog.LevelWarn
	case "error":
		options.Level = slog.LevelError
	default:
		return nil, nil, errors.New("LECTIVANE_LOG_LEVEL must be debug, info, warn, error or off")
	}
	text := slog.NewTextHandler(console, options)
	if dir == "" {
		return slog.New(text), closeLog, nil
	}
	file, err := openLogFiles(dir, console, 10<<20)
	if err != nil {
		logger := slog.New(text)
		logger.Error("Log directory unavailable. Using console only. Check ownership and private permissions.")
		return logger, closeLog, nil
	}
	return slog.New(slog.NewMultiHandler(text, slog.NewJSONHandler(file, options))), file.close, nil
}

var logNames = [...]string{"lectivane.log", "lectivane.1.log", "lectivane.2.log"}

type logFiles struct {
	mu          sync.Mutex
	root        *os.Root
	file        *os.File
	size, limit int64
	console     io.Writer
}

func openLogFiles(dir string, console io.Writer, limit int64) (*logFiles, error) {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || !privateOwner(info) || runtime.GOOS != "windows" && info.Mode().Perm() != 0700 {
		return nil, os.ErrPermission
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	f := &logFiles{root: root, limit: limit, console: console}
	if err = f.open(); err != nil {
		f.close()
		return nil, err
	}
	return f, nil
}

func (f *logFiles) check(name string) (os.FileInfo, error) {
	st, err := f.root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !st.Mode().IsRegular() || !privateOwner(st) || runtime.GOOS != "windows" && st.Mode().Perm() != 0600 {
		return nil, os.ErrPermission
	}
	return st, nil
}

func (f *logFiles) open() error {
	st, err := f.check(logNames[0])
	if err != nil {
		return err
	}
	flags := os.O_WRONLY | os.O_APPEND
	if st == nil {
		flags |= os.O_CREATE | os.O_EXCL
	}
	out, err := f.root.OpenFile(logNames[0], flags, 0600)
	if err != nil {
		return err
	}
	actual, err := out.Stat()
	if err != nil || st != nil && !os.SameFile(st, actual) {
		_ = out.Close()
		return os.ErrPermission
	}
	f.file, f.size = out, actual.Size()
	return nil
}

func (f *logFiles) rotate() error {
	if err := f.file.Close(); err != nil {
		return err
	}
	f.file = nil
	for _, name := range logNames {
		if _, err := f.check(name); err != nil {
			return err
		}
	}
	for i := len(logNames) - 1; i > 0; i-- {
		if err := f.root.Rename(logNames[i-1], logNames[i]); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return f.open()
}

func (f *logFiles) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.file == nil {
		return 0, os.ErrClosed
	}
	var err error
	if f.size+int64(len(p)) > f.limit {
		err = f.rotate()
	}
	var n int
	if err == nil {
		n, err = f.file.Write(p)
		f.size += int64(n)
	}
	if err != nil {
		f.stop()
		_, _ = fmt.Fprintln(f.console, "Log file write failed. Using console only.")
	}
	return n, err
}

func (f *logFiles) stop() {
	if f.file != nil {
		if err := f.file.Close(); err != nil {
			_, _ = fmt.Fprintln(f.console, "Could not close the log file cleanly.")
		}
		f.file = nil
	}
	if f.root != nil {
		_ = f.root.Close()
		f.root = nil
	}
}
func (f *logFiles) close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stop()
}

// net/http may include remote addresses, input and panic details in its log.
type HTTPErrorLog struct{}

func (HTTPErrorLog) Write(p []byte) (int, error) {
	slog.Error("HTTP connection failed")
	return len(p), nil
}

func logHTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		out := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				slog.Error("HTTP handler failed")
				if out.Status() != 0 {
					panic(http.ErrAbortHandler)
				}
				send(out, http.StatusInternalServerError, M{"error": "Erreur du serveur Lectivane."})
				return
			}
			status := out.Status()
			if status == 0 {
				status = 200
			}
			duration := time.Since(start)
			level := slog.LevelDebug
			switch {
			case status >= 500:
				level = slog.LevelError
			case status == 429 || status == 403 || status == 401 && r.Method == http.MethodPost:
				level = slog.LevelWarn
			case r.URL.Path == "/health" || r.URL.Path == "/api/events" || strings.HasPrefix(r.URL.Path, "/assets/"):
				return
			case r.URL.Path == "/api/installation" && r.Method == http.MethodPost:
				level = slog.LevelInfo
			}
			if !slog.Default().Enabled(r.Context(), level) {
				return
			}
			area := "web"
			switch r.URL.Path {
			case "/api/installation":
				area = "installation"
			case "/api/setup", "/api/login", "/api/logout":
				area = "authentication"
			case "/health":
				area = "health"
			default:
				if strings.HasPrefix(r.URL.Path, "/api/") {
					area = "api"
				}
			}
			slog.Log(r.Context(), level, "HTTP request", "area", area, "status", status, "duration_ms", duration.Milliseconds())
		}()
		next.ServeHTTP(out, r)
	})
}
