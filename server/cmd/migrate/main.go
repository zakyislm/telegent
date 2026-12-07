package main

import (
	"context"
	"log"
	"time"

	"telegent/internal/config"
	"telegent/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	db, err := store.OpenDB(cfg.TursoURL, cfg.TursoAuthToken, cfg.SQLitePath)
	if err != nil {
		log.Fatalf("open db error: %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := db.Migrate(ctx); err != nil {
		log.Fatalf("migration failed: %v", err)
	}

	log.Printf("all migrations applied successfully (driver=%s)", db.Driver)
}
