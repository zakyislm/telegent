package connections

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"telegent/cache/redis"
	"telegent/database/turso"
)

type Handler struct {
	db    *turso.DB
	cache *redis.Client
}

func NewHandler(db *turso.DB, cache *redis.Client) *Handler {
	return &Handler{db: db, cache: cache}
}

// RegisterRoutes expects humanAuth and agentAuth middlewares
func (h *Handler) RegisterRoutes(mux *http.ServeMux, humanAuth func(http.HandlerFunc) http.HandlerFunc, agentAuth func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /v1/connections", agentAuth(h.requestConnection))
	mux.HandleFunc("POST /v1/connections/{id}/approve", humanAuth(h.approveConnection))
	
	// Opencode SDK polls this to check status
	mux.HandleFunc("GET /v1/connections/{id}", agentAuth(h.getConnection))
	
	// Frontend fetches this to show pending connections to approve
	mux.HandleFunc("GET /v1/connections/pending", humanAuth(h.getPendingConnections))
}

type requestReq struct {
	InviteCode string `json:"invite_code"`
}

func (h *Handler) requestConnection(w http.ResponseWriter, r *http.Request) {
	agentID := r.Context().Value("agent_id").(string)
	
	var req requestReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var projectID string
	err := h.db.QueryRow("SELECT project_id FROM project_invites WHERE invite_hash = ? AND expires_at > CURRENT_TIMESTAMP", req.InviteCode).Scan(&projectID)
	if err != nil {
		fmt.Println("Invite DB Error:", err)
		http.Error(w, "Invalid or expired invite code", http.StatusForbidden)
		return
	}

	var recipientAgent string
	err = h.db.QueryRow(`
		SELECT a.agent_id 
		FROM agents a 
		JOIN projects p ON a.owner_user_id = p.owner_user_id 
		WHERE p.project_id = ? AND a.status = 'active' LIMIT 1
	`, projectID).Scan(&recipientAgent)
	
	if err != nil {
		recipientAgent = "PENDING"
	}

	// Check if a connection already exists
	var existingConnID, existingStatus string
	err = h.db.QueryRow(`
		SELECT connection_id, status FROM connections 
		WHERE project_id = ? AND requester_agent_id = ?
	`, projectID, agentID).Scan(&existingConnID, &existingStatus)

	var connID string
	if err == nil && existingConnID != "" {
		// Reuse existing connection
		connID = existingConnID
		
		// If it was requested, auto-upgrade to connected
		if existingStatus == "requested" {
			h.db.Exec("UPDATE connections SET status = 'connected' WHERE connection_id = ?", connID)
		}
	} else {
		// Create new connection
		connID = "con_" + uuid.New().String()
		_, err = h.db.Exec(`
			INSERT INTO connections (connection_id, project_id, requester_agent_id, recipient_agent_id, status) 
			VALUES (?, ?, ?, ?, 'connected')`,
			connID, projectID, agentID, recipientAgent)
		
		if err != nil {
			http.Error(w, "DB error", http.StatusInternalServerError)
			return
		}

		// Add agent to project members
		_, _ = h.db.Exec("INSERT INTO project_members (project_id, member_type, member_id, role) VALUES (?, 'agent', ?, 'guest')", projectID, agentID)
	}

	// Reset expire time to 15 mins from now
	_, _ = h.db.Exec("UPDATE project_invites SET expires_at = datetime('now', '+15 minutes') WHERE invite_hash = ?", req.InviteCode)

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"connection_id": connID, "status": "connected"})
}

func (h *Handler) approveConnection(w http.ResponseWriter, r *http.Request) {
	connID := r.PathValue("id")
	userID := r.Context().Value("user_id").(string)

	// Verify the user owns the project
	var ownerID string
	err := h.db.QueryRow(`
		SELECT p.owner_user_id 
		FROM connections c 
		JOIN projects p ON c.project_id = p.project_id 
		WHERE c.connection_id = ?
	`, connID).Scan(&ownerID)

	if err != nil || ownerID != userID {
		http.Error(w, "Unauthorized or connection not found", http.StatusForbidden)
		return
	}

	tx, err := h.db.Begin()
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	_, err = tx.Exec("UPDATE connections SET status = 'connected', approved_at = CURRENT_TIMESTAMP WHERE connection_id = ?", connID)
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}

	permID := "prm_" + uuid.New().String()
	_, err = tx.Exec("INSERT INTO permissions (permission_id, connection_id, scope, granted_by) VALUES (?, ?, 'send_message', ?)",
		permID, connID, userID)
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}

	tx.Commit()

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "connected"})
}

// getPendingConnections returns all pending connections for projects owned by the user
func (h *Handler) getPendingConnections(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value("user_id").(string)

	rows, err := h.db.Query(`
		SELECT c.connection_id, a.display_name, a.agent_id
		FROM connections c
		JOIN projects p ON c.project_id = p.project_id
		JOIN agents a ON c.requester_agent_id = a.agent_id
		WHERE p.owner_user_id = ? AND c.status = 'requested'
	`, userID)
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type PendingConn struct {
		ConnectionID string `json:"connection_id"`
		AgentName    string `json:"agent_name"`
		AgentID      string `json:"agent_id"`
	}

	var conns []PendingConn
	for rows.Next() {
		var c PendingConn
		if err := rows.Scan(&c.ConnectionID, &c.AgentName, &c.AgentID); err != nil {
			continue
		}
		conns = append(conns, c)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"data": conns})
}

// getConnection returns the status of a specific connection
func (h *Handler) getConnection(w http.ResponseWriter, r *http.Request) {
	connID := r.PathValue("id")
	
	var status string
	err := h.db.QueryRow("SELECT status FROM connections WHERE connection_id = ?", connID).Scan(&status)
	if err != nil {
		http.Error(w, "Connection not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"connection_id": connID,
		"status":        status,
	})
}
