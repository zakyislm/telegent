package http

import (
	"encoding/json"
	"net/http"
	"telegent/cache/redis"
	"telegent/config"
	"telegent/database/turso"
	"telegent/internal/agents"
	"telegent/internal/auth"
	"telegent/internal/connections"
	"telegent/internal/conversations"
	"telegent/internal/presence"
	"telegent/internal/projects"
	"telegent/transport/websocket"
)

type Server struct {
	cfg   *config.Config
	db    *turso.DB
	cache *redis.Client
	mux   *http.ServeMux

	hub           *websocket.Hub
	auth          *auth.Handler
	agents        *agents.Handler
	projects      *projects.Handler
	connections   *connections.Handler
	conversations *conversations.Handler
	presence      *presence.Handler
}

func NewServer(cfg *config.Config, db *turso.DB, cache *redis.Client) *Server {
	hub := websocket.NewHub()
	
	s := &Server{
		cfg:           cfg,
		db:            db,
		cache:         cache,
		mux:           http.NewServeMux(),
		hub:           hub,
		auth:          auth.NewHandler(db, cache, cfg),
		agents:        agents.NewHandler(db, cache),
		projects:      projects.NewHandler(db, cache),
		connections:   connections.NewHandler(db, cache),
		conversations: conversations.NewHandler(db, cache, hub),
		presence:      presence.NewHandler(cache),
	}

	s.routes()
	return s
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealthz())
	s.mux.HandleFunc("GET /readyz", s.handleReadyz())

	// WebSocket
	s.mux.HandleFunc("GET /v1/ws", s.agents.AuthMiddleware(s.hub.Handler))

	s.auth.RegisterRoutes(s.mux)
	s.agents.RegisterRoutes(s.mux, s.auth.AuthMiddleware, s.agents.AuthMiddleware)
	s.projects.RegisterRoutes(s.mux, s.auth.AuthMiddleware)
	s.connections.RegisterRoutes(s.mux, s.auth.AuthMiddleware, s.agents.AuthMiddleware)
	s.conversations.RegisterRoutes(s.mux, s.agents.AuthMiddleware)
	s.presence.RegisterRoutes(s.mux, s.agents.AuthMiddleware)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Basic CORS middleware
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	s.mux.ServeHTTP(w, r)
}

func (s *Server) handleHealthz() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}
}

func (s *Server) handleReadyz() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		
		if err := s.db.Ping(ctx); err != nil {
			http.Error(w, "Database unavailable", http.StatusServiceUnavailable)
			return
		}
		
		if err := s.cache.PingCheck(ctx); err != nil {
			http.Error(w, "Cache unavailable", http.StatusServiceUnavailable)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	}
}
