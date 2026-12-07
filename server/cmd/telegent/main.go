package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"telegent/internal/config"
	"telegent/internal/store"
	transportHttp "telegent/internal/transport/http"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("startup error: %v\n", err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config load: %w", err)
	}

	db, err := store.OpenDB(cfg.TursoURL, cfg.TursoAuthToken, cfg.SQLitePath)
	if err != nil {
		return fmt.Errorf("db open: %w", err)
	}
	defer db.Close()

	if cfg.AutoMigrate {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err = db.Migrate(ctx)
		cancel()
		if err != nil {
			return fmt.Errorf("auto-migrate: %w", err)
		}
	}

	cache, err := store.OpenCache(cfg.RedisURL, cfg.RedisToken)
	if err != nil {
		return fmt.Errorf("cache open: %w", err)
	}
	defer cache.Close()

	srv := transportHttp.NewServer(cfg, db, cache)

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errChan := make(chan error, 1)
	go func() {
		log.Printf("telegent server listening on :%s (db=%s, cache=%s, dev_mode=%t, google_oauth=%t)",
			cfg.Port, db.Driver, cache.Backend(), cfg.DevMode, cfg.GoogleOAuthEnabled())
		errChan <- httpServer.ListenAndServe()
	}()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errChan:
		if err != nil && err != http.ErrServerClosed {
			return fmt.Errorf("server error: %w", err)
		}
	case sig := <-sigChan:
		log.Printf("received signal %s; shutting down...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(ctx); err != nil {
			return fmt.Errorf("server shutdown: %w", err)
		}
		log.Println("server stopped gracefully")
	}

	return nil
}
