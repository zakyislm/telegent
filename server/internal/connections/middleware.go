package connections

import (
	"net/http"
)

func (h *Handler) ConnectionGuard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		agentID := r.Context().Value("agent_id").(string)
		
		// Typically, the connection ID or recipient is determined by the route or payload.
		// For MVP, if a messaging route expects ?project_id=... we could check it here.
		// To keep it simple, we just export a helper function that the messages package can call,
		// rather than a full HTTP middleware, since the parameters might be in the request body.
		
		_ = agentID
		next.ServeHTTP(w, r)
	}
}

func (h *Handler) IsConnected(requesterAgentID, projectID string) bool {
	var status string
	err := h.db.QueryRow(`
		SELECT status FROM connections 
		WHERE requester_agent_id = ? AND project_id = ?
	`, requesterAgentID, projectID).Scan(&status)
	
	return err == nil && status == "connected"
}
