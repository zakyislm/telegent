package agents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
)

func (h *Handler) AuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			http.Error(w, "Unauthorized: Missing or invalid agent credential", http.StatusUnauthorized)
			return
		}

		credential := authHeader[7:]
		hash := sha256.Sum256([]byte(credential))
		credHash := hex.EncodeToString(hash[:])

		var agentID string
		err := h.db.QueryRow("SELECT agent_id FROM agent_credentials WHERE credential_hash = ?", credHash).Scan(&agentID)
		if err != nil {
			http.Error(w, "Unauthorized: Invalid agent credential", http.StatusUnauthorized)
			return
		}

		// Update last_used_at async
		go func() {
			h.db.Exec("UPDATE agent_credentials SET last_used_at = CURRENT_TIMESTAMP WHERE credential_hash = ?", credHash)
		}()

		ctx := context.WithValue(r.Context(), "agent_id", agentID)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}
