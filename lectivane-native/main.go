// Lectivane serves the embedded web client and manages the shared database.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"lectivane.local/native/internal/assistant"
	"lectivane.local/native/internal/core"
)

// The original PNG plates stay with the sources. Serve only the web editions.
//
//go:embed public/*.html public/*.js public/*.css public/assets/logos public/assets/reader public/assets/*.svg public/assets/*.woff2 public/assets/*.txt public/assets/*.webp
var web embed.FS

const version = "1.9.0-go.1"

// Set at link time in the official image. No runtime switch disables the mount check.
var container string

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
func checkHealth(ctx context.Context, port string) error {
	cl := http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort("127.0.0.1", port)+"/health", nil)
	if err != nil {
		return err
	}
	res, err := cl.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var health struct {
		OK              bool
		Version, Engine string
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 4097))
	if err != nil || len(body) > 4096 || res.StatusCode != http.StatusOK ||
		json.Unmarshal(body, &health) != nil || !health.OK || health.Version != version || health.Engine != "go" {
		return errors.New("serveur Lectivane indisponible ou version différente")
	}
	return nil
}

func startupColor(terminal bool) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	switch os.Getenv("LECTIVANE_COLOR") {
	case "always":
		return true
	case "", "auto":
		return terminal && os.Getenv("TERM") != "dumb" && (runtime.GOOS != "windows" || os.Getenv("WT_SESSION") != "" || os.Getenv("TERM") != "")
	default:
		return false
	}
}

func run(ctx context.Context, args []string) (result error) {
	flags := flag.NewFlagSet("lectivane", flag.ContinueOnError)
	relay := flags.Bool("assistant", false, "Exécuter le relais MCP optionnel, sans ouvrir la base")
	migrate := flags.String("migrate-from", "", "Copier une base Lectivane existante et quitter")
	health := flags.Bool("health", false, "Vérifier le serveur")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *relay {
		return assistant.Run(ctx)
	}
	port := env("PORT", "8792")
	if *health {
		return checkHealth(ctx, port)
	}
	if *migrate == "" {
		dir := ""
		switch os.Getenv("LECTIVANE_LOG_FILE") {
		case "", "false":
		case "true":
			dir = "logs"
			if container == "docker" {
				dir = "/logs"
			}
		default:
			return errors.New("LECTIVANE_LOG_FILE must be true or false")
		}
		logger, closeLog, err := core.OpenServerLog(os.Stderr, os.Getenv("LECTIVANE_LOG_LEVEL"), dir)
		if err != nil {
			return err
		}
		previous := slog.Default()
		slog.SetDefault(logger)
		defer func() {
			if result != nil {
				logger.Error("Server stopped with an error", "type", fmt.Sprintf("%T", result))
			} else {
				logger.Info("Server stopped")
			}
			slog.SetDefault(previous)
			closeLog()
		}()
		logger.Info("Starting Lectivane", "version", version)
	}
	ui, err := fs.Sub(web, "public")
	if err != nil {
		return err
	}
	data, err := filepath.Abs(env("DATA_DIR", "data-native"))
	if err != nil {
		return err
	}
	if _, err = os.Stat(filepath.Join(data, "lectivane.sqlite")); !os.IsNotExist(err) {
		return errors.New("utilisez un dossier distinct de Lectivane 0.6")
	}
	if *migrate != "" {
		if os.Getenv("LECTIVANE_DATABASE_URL") != "" || os.Getenv("LECTIVANE_DATABASE_URL_FILE") != "" {
			return errors.New("l’option -migrate-from est réservée à SQLite")
		}
		if err = core.Migrate(ctx, *migrate, data); err != nil {
			return err
		}
		fmt.Println("Copie migrée et vérifiée. Le serveur peut démarrer.")
		return nil
	}
	defaults, err := core.ReadDeployment(os.Getenv)
	if err != nil {
		return err
	}
	downloads, err := filepath.Abs(env("DOWNLOAD_DIR", "downloads-native"))
	if err != nil {
		return err
	}
	if secret := os.Getenv("PROXY_AUTH_SECRET"); secret != "" && len(secret) < 32 {
		return errors.New("le secret du proxy est trop court")
	}
	if container == "docker" {
		lock, err := core.LockDockerVolumes(data, downloads)
		if err != nil {
			return err
		}
		defer lock.Close()
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(env("HOST", "127.0.0.1"), port))
	if err != nil {
		return err
	}
	defer listener.Close()
	if err = os.MkdirAll(downloads, 0700); err != nil {
		return err
	}
	config := core.Config{Downloads: downloads, Offline: os.Getenv("LECTIVANE_OFFLINE") == "1", Setup: os.Getenv("SETUP_TOKEN"), Proxy: os.Getenv("PROXY_AUTH_SECRET"), Version: version, Secure: os.Getenv("COOKIE_SECURE") == "true"}
	config.Defaults = defaults
	config.Owner = os.Getenv("LECTIVANE_OWNER")
	config.OwnerPasswordFile = os.Getenv("LECTIVANE_OWNER_PASSWORD_FILE")
	app, err := core.StartServer(ctx, data, config, ui, container == "docker")
	if err != nil {
		return err
	}
	defer app.Close()
	server := &http.Server{Handler: app, ErrorLog: log.New(core.HTTPErrorLog{}, "", 0), ReadHeaderTimeout: 6 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
	info, err := os.Stdout.Stat()
	terminal := err == nil && info.Mode()&os.ModeCharDevice != 0
	addr := listener.Addr().(*net.TCPAddr)
	message := app.StartupMessage(addr, terminal, startupColor(terminal))
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	if slog.Default().Enabled(ctx, slog.LevelInfo) || !terminal && container != "docker" {
		fmt.Print(message)
	}
	slog.Info("Server listening", "port", addr.Port)
	select {
	case <-ctx.Done():
	case err := <-done:
		return err
	}
	timeout, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = server.Shutdown(timeout); err != nil {
		_ = server.Close()
	}
	return nil
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])
	stop()
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		slog.Error("Lectivane", "erreur", err)
		os.Exit(1)
	}
}
