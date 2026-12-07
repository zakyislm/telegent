package agents

import (
	"context"
	"net/http"
	"time"

	"telegent/internal/common"
)

// ResolveAgentToken validates a sliding-window agent session token and returns the agent_id.
func (h *Handler) ResolveAgentToken(ctx context.Context, token string) (string, bool) {
	if token == "" {
		return "", false
	}
	agentID, err := h.cache.Get(ctx, "agent_session:"+token)
	if err != nil || agentID == "" {
		return "", false
	}
	// Reject if agent was revoked after issuing the session token.
	var status string
	if err := h.db.QueryRowContext(ctx, "SELECT status FROM agents WHERE agent_id = ?", agentID).Scan(&status); err != nil || status == "revoked" {
		_ = h.cache.Del(ctx, "agent_session:"+token)
		return "", false
	}
	// Extend 1-hour sliding TTL.
	_ = h.cache.Set(ctx, "agent_session:"+token, agentID, 1*time.Hour)
	return agentID, true
}

// AuthMiddleware requires a valid agent session token (Bearer header or ?token= for WebSockets).
func (h *Handler) AuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := common.ExtractBearerToken(r, true)
		agentID, ok := h.ResolveAgentToken(r.Context(), token)
		if !ok {
			common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Invalid or expired agent session token")
			return
		}
		ctx := common.WithAgentID(r.Context(), agentID)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}

// DualAuthMiddleware accepts either a valid agent session token or a valid human session token.
// Supports Authorization: Bearer <token> and ?token=<token> (for browser/CLI WebSocket connections).
func (h *Handler) DualAuthMiddleware(resolveHuman func(context.Context, string) (string, bool)) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			token := common.ExtractBearerToken(r, true)
			if token == "" {
				common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Missing bearer token")
				return
			}
			if agentID, ok := h.ResolveAgentToken(r.Context(), token); ok {
				next.ServeHTTP(w, r.WithContext(common.WithAgentID(r.Context(), agentID)))
				return
			}
			if userID, ok := resolveHuman(r.Context(), token); ok {
				next.ServeHTTP(w, r.WithContext(common.WithUserID(r.Context(), userID)))
				return
			}
			common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Invalid or expired session token")
		}
	}
}
