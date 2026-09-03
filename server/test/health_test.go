package test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"telegent/config"
	transportHttp "telegent/transport/http"
)

func TestHealthzEndpoint(t *testing.T) {
	// Setup empty/mock dependencies since /healthz doesn't use DB/Redis
	cfg := &config.Config{}
	srv := transportHttp.NewServer(cfg, nil, nil)

	req, err := http.NewRequest("GET", "/healthz", nil)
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
