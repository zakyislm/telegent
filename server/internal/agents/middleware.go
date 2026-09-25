package agents

import (
	"context"
	"net/http"
	"strings"
	"time"
)

func (h *Handler) AuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			http.Error(w, "Unauthorized: Missing or invalid agent credential", http.StatusUnauthorized)
			return
		}

		sessionToken := authHeader[7:]

		// Get agent_id from Redis
		agentID, err := h.cache.Get(r.Context(), "agent_session:"+sessionToken).Result()
		if err != nil || agentID == "" {
			http.Error(w, "Unauthorized: Invalid or expired session", http.StatusUnauthorized)
			return
		}

		// Extend session sliding window by 1 hour
		h.cache.Set(r.Context(), "agent_session:"+sessionToken, agentID, 1*time.Hour)

		ctx := context.WithValue(r.Context(), "agent_id", agentID)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}
