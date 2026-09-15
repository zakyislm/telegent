package presence

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"telegent/cache/redis"
)

type Handler struct {
	cache *redis.Client
}

func NewHandler(cache *redis.Client) *Handler {
	return &Handler{cache: cache}
}

// RegisterRoutes expects agentAuth
func (h *Handler) RegisterRoutes(mux *http.ServeMux, agentAuth func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /v1/agents/{id}/heartbeat", agentAuth(h.heartbeat))
	mux.HandleFunc("GET /v1/agents/{id}/presence", h.getPresence) // Public or requires auth? Let's leave open for MVP.
}

func (h *Handler) heartbeat(w http.ResponseWriter, r *http.Request) {
	agentID := r.PathValue("id")
	// Verify agentID matches auth context
	authAgent := r.Context().Value("agent_id").(string)
	if agentID != authAgent {
		http.Error(w, "Cannot heartbeat for another agent", http.StatusForbidden)
		return
	}

	key := fmt.Sprintf("presence:%s", agentID)
	h.cache.Set(r.Context(), key, "online", 60*time.Second)

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) getPresence(w http.ResponseWriter, r *http.Request) {
	agentID := r.PathValue("id")
	key := fmt.Sprintf("presence:%s", agentID)
	
	status := "offline"
	val, err := h.cache.Get(r.Context(), key).Result()
	if err == nil && val == "online" {
		status = "online"
	}

	json.NewEncoder(w).Encode(map[string]string{"agent_id": agentID, "status": status})
}
