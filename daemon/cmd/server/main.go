package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"distsys.studio/daemon/internal/api"
	"distsys.studio/daemon/internal/db"
	"distsys.studio/daemon/internal/workspace"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP/WebSocket listen address")
	curriculumDir := flag.String("curriculum", "../curriculum", "Path to immutable curriculum directory")
	dataDir := flag.String("data-dir", "./data", "Path to SQLite data directory")
	workspacesDir := flag.String("workspaces-dir", "./workspaces", "Path to isolated user workspaces directory")
	flag.Parse()

	dbPath := filepath.Join(*dataDir, "studio.db")
	store, err := db.Open(dbPath)
	if err != nil {
		log.Fatalf("[daemon] failed to open sqlite db at %s: %v", dbPath, err)
	}
	defer store.Close()

	wsMgr, err := workspace.NewManager(*curriculumDir, *workspacesDir)
	if err != nil {
		log.Fatalf("[daemon] failed to initialize workspace manager: %v", err)
	}

	srv := api.NewServer(store, wsMgr)
	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("[distsys-studio-daemon] listening on http://localhost%s (curriculum=%s, db=%s)",
			*addr, wsMgr.CurriculumDir(), store.Path())
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[daemon] server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Println("[distsys-studio-daemon] shutting down gracefully...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
