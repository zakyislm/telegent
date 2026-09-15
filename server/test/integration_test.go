package test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"telegent/cache/redis"
	"telegent/config"
	"telegent/database/turso"
	transportHttp "telegent/transport/http"

	"github.com/joho/godotenv"
)

func TestReadyzEndpointLive(t *testing.T) {
	_ = godotenv.Load("../.env")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	db, err := turso.Open(cfg.TursoURL, cfg.TursoAuthToken)
	if err != nil {
		t.Fatalf("failed to open turso: %v", err)
	}
	defer db.Close()

	cache, err := redis.Open(cfg.RedisURL, cfg.RedisToken)
	if err != nil {
		t.Fatalf("failed to open redis: %v", err)
	}
	defer cache.Close()

	srv := transportHttp.NewServer(cfg, db, cache)

	req, err := http.NewRequest("GET", "/readyz", nil)
	if err != nil {
		t.Fatal(err)
	}

	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)

	if status := rr.Code; status != http.StatusOK {
		t.Errorf("handler returned wrong status code: got %v want %v", status, http.StatusOK)
	}

	var resp map[string]string
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp["status"] != "ok" {
		t.Errorf("expected status ok, got %v", resp["status"])
	}
}
