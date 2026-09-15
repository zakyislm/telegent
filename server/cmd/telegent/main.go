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

	"telegent/cache/redis"
	"telegent/config"
	"telegent/database/turso"
	transportHttp "telegent/transport/http"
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

	db, err := turso.Open(cfg.TursoURL, cfg.TursoAuthToken)
	if err != nil {
		return fmt.Errorf("turso open: %w", err)
	}
	defer db.Close()

	cache, err := redis.Open(cfg.RedisURL, cfg.RedisToken)
	if err != nil {
		return fmt.Errorf("redis open: %w", err)
	}
	defer cache.Close()

	srv := transportHttp.NewServer(cfg, db, cache)

	httpServer := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: srv,
	}

	errChan := make(chan error, 1)
	go func() {
		log.Printf("server listening on port %s", cfg.Port)
		errChan <- httpServer.ListenAndServe()
	}()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errChan:
		return fmt.Errorf("server error: %w", err)
	case sig := <-sigChan:
		log.Printf("received signal: %s. shutting down...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(ctx); err != nil {
			return fmt.Errorf("server shutdown error: %w", err)
		}
		log.Println("server stopped gracefully")
	}

	return nil
}
