package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"loom_trace/internal/server"
)

//go:embed all:web_dist
var embeddedWeb embed.FS

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	cfg := server.Config{
		ListenAddr:    envOr("LISTEN_ADDR", "127.0.0.1:8084"),
		DataDir:       envOr("DATA_DIR", "./data"),
		AgentBinDir:   envOr("AGENT_BIN_DIR", "./agents"),
		PublicBaseURL: envOr("PUBLIC_BASE_URL", ""),
		AdminPasscode: envOr("ADMIN_PASSCODE", "loom2026"),
	}

	subWeb, err := fs.Sub(embeddedWeb, "web_dist")
	if err != nil {
		log.Fatalf("embed web_dist: %v", err)
	}
	cfg.WebFS = subWeb

	store, err := server.OpenStore(cfg.DataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer store.Close()

	srv := server.NewServer(cfg, store)
	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("LoomTrace server listening on %s (data=%s, agents=%s)", cfg.ListenAddr, cfg.DataDir, cfg.AgentBinDir)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
}
