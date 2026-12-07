package auth

import (
	"context"
	"net/http"

	"telegent/internal/common"
)

// ResolveHumanToken looks up a human session token in cache and returns its user_id.
func (h *Handler) ResolveHumanToken(ctx context.Context, token string) (string, bool) {
	if token == "" {
		return "", false
	}
	userID, err := h.cache.Get(ctx, "session:"+token)
	if err != nil || userID == "" {
		return "", false
	}
	return userID, true
}

// AuthMiddleware requires a valid human session token in Authorization: Bearer <token>.
func (h *Handler) AuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := common.ExtractBearerToken(r, false)
		userID, ok := h.ResolveHumanToken(r.Context(), token)
		if !ok {
			common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Invalid or expired human session token")
			return
		}
		ctx := common.WithUserID(r.Context(), userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	}
}
