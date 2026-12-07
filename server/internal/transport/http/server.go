package http

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"telegent/internal/agents"
	"telegent/internal/audit"
	"telegent/internal/auth"
	"telegent/internal/common"
	"telegent/internal/config"
	"telegent/internal/connections"
	"telegent/internal/conversations"
	"telegent/internal/presence"
	"telegent/internal/projects"
	"telegent/internal/store"
	"telegent/internal/transport/websocket"
)

type Server struct {
	cfg   *config.Config
	db    *store.DB
	cache store.Cache
	mux   *http.ServeMux

	hub           *websocket.Hub
	audit         *audit.Recorder
	auth          *auth.Handler
	agents        *agents.Handler
	projects      *projects.Handler
	connections   *connections.Handler
	conversations *conversations.Handler
	presence      *presence.Handler
}

func NewServer(cfg *config.Config, db *store.DB, cache store.Cache) *Server {
	var originPatterns []string
	for _, o := range cfg.AllowedOrigins {
		if u, err := url.Parse(o); err == nil && u.Host != "" {
			originPatterns = append(originPatterns, u.Host)
		} else if o != "" {
			originPatterns = append(originPatterns, o)
		}
	}

	hub := websocket.NewHub(originPatterns)
	auditor := audit.NewRecorder(db)

	s := &Server{
		cfg:           cfg,
		db:            db,
		cache:         cache,
		mux:           http.NewServeMux(),
		hub:           hub,
		audit:         auditor,
		auth:          auth.NewHandler(db, cache, cfg, auditor),
		agents:        agents.NewHandler(db, cache, auditor, hub),
		projects:      projects.NewHandler(db, cache, auditor),
		connections:   connections.NewHandler(db, cache, cfg, auditor),
		conversations: conversations.NewHandler(db, cache, hub, auditor),
		presence:      presence.NewHandler(cache),
	}

	// Mark agents online and replay queued offline messages whenever they connect over WS.
	hub.SetOnConnect(func(ctx context.Context, actorType, actorID string) {
		if actorType == "agent" {
			if cache != nil {
				_ = cache.Set(ctx, "presence:"+actorID, "online", 60*time.Second)
			}
			if db != nil {
				s.conversations.DeliverQueuedMessages(ctx, actorID)
			}
		}
	})

	s.routes()
	return s
}

func (s *Server) routes() {
	dualAuth := s.agents.DualAuthMiddleware(s.auth.ResolveHumanToken)

	s.mux.HandleFunc("GET /healthz", s.handleHealthz())
	s.mux.HandleFunc("GET /readyz", s.handleReadyz())
	s.mux.HandleFunc("GET /v1/ws", dualAuth(s.hub.Handler))

	s.auth.RegisterRoutes(s.mux)
	s.agents.RegisterRoutes(s.mux, s.auth.AuthMiddleware, s.agents.AuthMiddleware, dualAuth)
	s.projects.RegisterRoutes(s.mux, s.auth.AuthMiddleware, dualAuth)
	s.connections.RegisterRoutes(s.mux, s.auth.AuthMiddleware, s.agents.AuthMiddleware, dualAuth)
	s.conversations.RegisterRoutes(s.mux, s.agents.AuthMiddleware, dualAuth)
	s.presence.RegisterRoutes(s.mux, s.agents.AuthMiddleware, dualAuth)
	s.audit.RegisterRoutes(s.mux, s.auth.AuthMiddleware)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Panic recovery
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("http: panic recovered on %s %s: %v", r.Method, r.URL.Path, rec)
			common.WriteError(w, r, http.StatusInternalServerError, "internal_error", "Internal server error")
		}
	}()

	// Request ID propagation
	reqID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
	if reqID == "" {
		reqID = "req_" + uuid.NewString()
	}
	w.Header().Set("X-Request-ID", reqID)
	r = r.WithContext(common.WithRequestID(r.Context(), reqID))

	// Security headers
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")

	// Origin-checked CORS
	origin := r.Header.Get("Origin")
	if origin != "" && s.isOriginAllowed(origin) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Request-ID")
		w.Header().Set("Access-Control-Max-Age", "3600")
	}

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	s.mux.ServeHTTP(w, r)
}

func (s *Server) isOriginAllowed(origin string) bool {
	if s.cfg == nil || len(s.cfg.AllowedOrigins) == 0 {
		return true
	}
	for _, allowed := range s.cfg.AllowedOrigins {
		if allowed == "*" || strings.EqualFold(allowed, origin) {
			return true
		}
	}
	return false
}

func (s *Server) handleHealthz() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		common.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

func (s *Server) handleReadyz() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if s.db == nil {
			common.WriteError(w, r, http.StatusServiceUnavailable, "db_unconfigured", "Database not initialized")
			return
		}
		if err := s.db.Ping(ctx); err != nil {
			common.WriteError(w, r, http.StatusServiceUnavailable, "db_unavailable", "Database unavailable")
			return
		}
		if s.cache == nil {
			common.WriteError(w, r, http.StatusServiceUnavailable, "cache_unconfigured", "Cache not initialized")
			return
		}
		if err := s.cache.Ping(ctx); err != nil {
			common.WriteError(w, r, http.StatusServiceUnavailable, "cache_unavailable", "Cache unavailable")
			return
		}
		common.WriteJSON(w, http.StatusOK, map[string]string{
			"status": "ok",
			"db":     s.db.Driver,
			"cache":  s.cache.Backend(),
		})
	}
}
