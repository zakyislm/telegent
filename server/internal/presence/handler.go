package presence

import (
	"fmt"
	"net/http"
	"time"

	"telegent/internal/common"
	"telegent/internal/store"
)

type Handler struct {
	cache store.Cache
}

func NewHandler(cache store.Cache) *Handler {
	return &Handler{cache: cache}
}

func (h *Handler) RegisterRoutes(
	mux *http.ServeMux,
	agentAuth func(http.HandlerFunc) http.HandlerFunc,
	dualAuth func(http.HandlerFunc) http.HandlerFunc,
) {
	mux.HandleFunc("POST /v1/agents/{id}/heartbeat", agentAuth(h.heartbeat))
	mux.HandleFunc("GET /v1/agents/{id}/presence", dualAuth(h.getPresence))
}

func (h *Handler) heartbeat(w http.ResponseWriter, r *http.Request) {
	agentID := r.PathValue("id")
	authAgent, ok := common.AgentIDFromContext(r.Context())
	if !ok || agentID != authAgent {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Cannot send heartbeat for another agent")
		return
	}

	key := fmt.Sprintf("presence:%s", agentID)
	if err := h.cache.Set(r.Context(), key, "online", 60*time.Second); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "cache_error", "Failed to update presence")
		return
	}

	common.WriteJSON(w, http.StatusOK, map[string]any{
		"agent_id": agentID,
		"status":   "online",
		"ttl":      60,
	})
}

func (h *Handler) getPresence(w http.ResponseWriter, r *http.Request) {
	agentID := r.PathValue("id")
	key := fmt.Sprintf("presence:%s", agentID)

	status := "offline"
	if val, err := h.cache.Get(r.Context(), key); err == nil && val == "online" {
		status = "online"
	}

	common.WriteJSON(w, http.StatusOK, map[string]string{
		"agent_id": agentID,
		"status":   status,
	})
}
