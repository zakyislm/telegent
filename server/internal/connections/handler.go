package connections

import (
	"database/sql"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"telegent/internal/audit"
	"telegent/internal/common"
	"telegent/internal/config"
	"telegent/internal/store"
)

type Handler struct {
	db    *store.DB
	cache store.Cache
	cfg   *config.Config
	audit *audit.Recorder
}

func NewHandler(db *store.DB, cache store.Cache, cfg *config.Config, auditor *audit.Recorder) *Handler {
	return &Handler{db: db, cache: cache, cfg: cfg, audit: auditor}
}

func (h *Handler) RegisterRoutes(
	mux *http.ServeMux,
	humanAuth func(http.HandlerFunc) http.HandlerFunc,
	agentAuth func(http.HandlerFunc) http.HandlerFunc,
	dualAuth func(http.HandlerFunc) http.HandlerFunc,
) {
	mux.HandleFunc("POST /v1/connections", agentAuth(h.requestConnection))
	mux.HandleFunc("GET /v1/connections", humanAuth(h.listConnections))
	mux.HandleFunc("GET /v1/connections/pending", humanAuth(h.getPendingConnections))
	mux.HandleFunc("GET /v1/connections/{id}", dualAuth(h.getConnection))
	mux.HandleFunc("POST /v1/connections/{id}/approve", humanAuth(h.approveConnection))
	mux.HandleFunc("POST /v1/connections/{id}/reject", humanAuth(h.rejectConnection))
	mux.HandleFunc("POST /v1/connections/{id}/revoke", humanAuth(h.revokeConnection))
}

type requestReq struct {
	InviteCode       string `json:"invite_code"`
	RecipientAgentID string `json:"recipient_agent_id,omitempty"`
}

func (h *Handler) requestConnection(w http.ResponseWriter, r *http.Request) {
	agentID, ok := common.AgentIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Agent authentication required")
		return
	}

	var req requestReq
	if err := common.DecodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.InviteCode) == "" {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_request", "invite_code is required")
		return
	}

	code := strings.TrimSpace(req.InviteCode)
	codeHash := common.SHA256Hex(code)

	var inviteID, projectID, ownerUserID string
	err := h.db.QueryRowContext(r.Context(), `
		SELECT i.invite_id, i.project_id, p.owner_user_id
		FROM project_invites i
		JOIN projects p ON p.project_id = i.project_id
		WHERE (i.invite_hash = ? OR i.invite_hash = ?)
		  AND i.used_at IS NULL
		  AND i.expires_at > CURRENT_TIMESTAMP
		LIMIT 1
	`, codeHash, code).Scan(&inviteID, &projectID, &ownerUserID)
	if err != nil {
		common.WriteError(w, r, http.StatusForbidden, "invalid_invite", "Invalid, used, or expired invite code")
		return
	}

	// Resolve optional explicit recipient agent (must exist and belong to project owner or project).
	var recipientParam any = nil
	if strings.TrimSpace(req.RecipientAgentID) != "" {
		var validAgent string
		if err := h.db.QueryRowContext(r.Context(),
			"SELECT agent_id FROM agents WHERE agent_id = ? AND status = 'active'",
			strings.TrimSpace(req.RecipientAgentID),
		).Scan(&validAgent); err != nil {
			common.WriteError(w, r, http.StatusBadRequest, "invalid_recipient", "Specified recipient agent not found or inactive")
			return
		}
		recipientParam = validAgent
	} else {
		// If the project owner has an active agent other than requester, record it as the default peer.
		var peerID string
		if err := h.db.QueryRowContext(r.Context(), `
			SELECT agent_id FROM agents
			WHERE owner_user_id = ? AND status = 'active' AND agent_id != ?
			ORDER BY created_at ASC LIMIT 1
		`, ownerUserID, agentID).Scan(&peerID); err == nil && peerID != "" {
			recipientParam = peerID
		}
	}

	// Reuse existing active or pending connection for this agent+project if present.
	var existingConnID, existingStatus string
	err = h.db.QueryRowContext(r.Context(), `
		SELECT connection_id, status FROM connections
		WHERE project_id = ? AND requester_agent_id = ? AND status IN ('requested', 'connected')
		LIMIT 1
	`, projectID, agentID).Scan(&existingConnID, &existingStatus)

	var convID string
	_ = h.db.QueryRowContext(r.Context(),
		"SELECT conversation_id FROM conversations WHERE project_id = ? ORDER BY created_at ASC LIMIT 1",
		projectID,
	).Scan(&convID)

	if err == nil && existingConnID != "" {
		common.WriteJSON(w, http.StatusOK, map[string]string{
			"connection_id":   existingConnID,
			"status":          existingStatus,
			"project_id":      projectID,
			"conversation_id": convID,
		})
		return
	}

	initialStatus := "requested"
	if h.cfg.AutoApproveConnections {
		initialStatus = "connected"
	}

	connID := "con_" + uuid.NewString()
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to start transaction")
		return
	}
	defer tx.Rollback()

	if initialStatus == "connected" {
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO connections (connection_id, project_id, requester_agent_id, recipient_agent_id, status, approved_at)
			VALUES (?, ?, ?, ?, 'connected', CURRENT_TIMESTAMP)
		`, connID, projectID, agentID, recipientParam); err != nil {
			common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to create connection")
			return
		}
		if err := grantConnectedMembership(r, tx, connID, projectID, agentID, ownerUserID, convID); err != nil {
			common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to grant permissions")
			return
		}
	} else {
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO connections (connection_id, project_id, requester_agent_id, recipient_agent_id, status)
			VALUES (?, ?, ?, ?, 'requested')
		`, connID, projectID, agentID, recipientParam); err != nil {
			common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to create connection request")
			return
		}
	}

	// Single-use invite consumption.
	if _, err := tx.ExecContext(r.Context(), "UPDATE project_invites SET used_at = CURRENT_TIMESTAMP WHERE invite_id = ?", inviteID); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to consume invite")
		return
	}

	if err := tx.Commit(); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to commit connection")
		return
	}

	h.audit.Record(r.Context(), "agent", agentID, "connection.requested", "connection", connID, projectID, map[string]string{"status": initialStatus})

	common.WriteJSON(w, http.StatusCreated, map[string]string{
		"connection_id":   connID,
		"status":          initialStatus,
		"project_id":      projectID,
		"conversation_id": convID,
	})
}

func (h *Handler) approveConnection(w http.ResponseWriter, r *http.Request) {
	connID := r.PathValue("id")
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	var ownerID, projectID, requesterAgentID, status string
	err := h.db.QueryRowContext(r.Context(), `
		SELECT p.owner_user_id, c.project_id, c.requester_agent_id, c.status
		FROM connections c
		JOIN projects p ON c.project_id = p.project_id
		WHERE c.connection_id = ?
	`, connID).Scan(&ownerID, &projectID, &requesterAgentID, &status)
	if err != nil || ownerID != userID {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Unauthorized or connection not found")
		return
	}
	if status != "requested" {
		common.WriteError(w, r, http.StatusConflict, "invalid_state", "Connection is not in requested state")
		return
	}

	var convID string
	_ = h.db.QueryRowContext(r.Context(),
		"SELECT conversation_id FROM conversations WHERE project_id = ? ORDER BY created_at ASC LIMIT 1",
		projectID,
	).Scan(&convID)

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to start transaction")
		return
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(r.Context(),
		"UPDATE connections SET status = 'connected', approved_at = CURRENT_TIMESTAMP WHERE connection_id = ?",
		connID,
	); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to approve connection")
		return
	}

	if err := grantConnectedMembership(r, tx, connID, projectID, requesterAgentID, userID, convID); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to grant connection permissions")
		return
	}

	if err := tx.Commit(); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to commit approval")
		return
	}

	h.audit.Record(r.Context(), "human", userID, "connection.approved", "connection", connID, projectID, map[string]string{"agent_id": requesterAgentID})

	common.WriteJSON(w, http.StatusOK, map[string]string{
		"connection_id":   connID,
		"status":          "connected",
		"project_id":      projectID,
		"conversation_id": convID,
	})
}

func grantConnectedMembership(r *http.Request, tx *sql.Tx, connID, projectID, agentID, grantedBy, convID string) error {
	for _, scope := range []string{"send_message", "read_messages"} {
		permID := "prm_" + uuid.NewString()
		if _, err := tx.ExecContext(r.Context(),
			"INSERT INTO permissions (permission_id, connection_id, scope, granted_by) VALUES (?, ?, ?, ?)",
			permID, connID, scope, grantedBy,
		); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(r.Context(),
		"INSERT OR IGNORE INTO project_members (project_id, member_type, member_id, role) VALUES (?, 'agent', ?, 'member')",
		projectID, agentID,
	); err != nil {
		return err
	}
	if convID != "" {
		_, _ = tx.ExecContext(r.Context(),
			"INSERT OR IGNORE INTO conversation_participants (conversation_id, agent_id) VALUES (?, ?)",
			convID, agentID,
		)
	}
	return nil
}

func (h *Handler) rejectConnection(w http.ResponseWriter, r *http.Request) {
	connID := r.PathValue("id")
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	var ownerID, projectID string
	err := h.db.QueryRowContext(r.Context(), `
		SELECT p.owner_user_id, c.project_id
		FROM connections c JOIN projects p ON c.project_id = p.project_id
		WHERE c.connection_id = ?
	`, connID).Scan(&ownerID, &projectID)
	if err != nil || ownerID != userID {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Unauthorized or connection not found")
		return
	}

	if _, err := h.db.ExecContext(r.Context(), "UPDATE connections SET status = 'rejected' WHERE connection_id = ?", connID); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to reject connection")
		return
	}

	h.audit.Record(r.Context(), "human", userID, "connection.rejected", "connection", connID, projectID, nil)
	common.WriteJSON(w, http.StatusOK, map[string]string{"connection_id": connID, "status": "rejected"})
}

func (h *Handler) revokeConnection(w http.ResponseWriter, r *http.Request) {
	connID := r.PathValue("id")
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	var ownerID, projectID, requesterAgentID string
	err := h.db.QueryRowContext(r.Context(), `
		SELECT p.owner_user_id, c.project_id, c.requester_agent_id
		FROM connections c JOIN projects p ON c.project_id = p.project_id
		WHERE c.connection_id = ?
	`, connID).Scan(&ownerID, &projectID, &requesterAgentID)
	if err != nil || ownerID != userID {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Unauthorized or connection not found")
		return
	}

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to start transaction")
		return
	}
	defer tx.Rollback()

	_, _ = tx.ExecContext(r.Context(), "UPDATE connections SET status = 'revoked', revoked_at = CURRENT_TIMESTAMP WHERE connection_id = ?", connID)
	_, _ = tx.ExecContext(r.Context(), "UPDATE permissions SET revoked_at = CURRENT_TIMESTAMP WHERE connection_id = ?", connID)
	_, _ = tx.ExecContext(r.Context(), "DELETE FROM project_members WHERE project_id = ? AND member_type = 'agent' AND member_id = ?", projectID, requesterAgentID)
	if err := tx.Commit(); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to revoke connection")
		return
	}

	h.audit.Record(r.Context(), "human", userID, "connection.revoked", "connection", connID, projectID, map[string]string{"agent_id": requesterAgentID})
	common.WriteJSON(w, http.StatusOK, map[string]string{"connection_id": connID, "status": "revoked"})
}

func (h *Handler) getPendingConnections(w http.ResponseWriter, r *http.Request) {
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT c.connection_id, c.project_id, p.name, a.agent_id, a.username, COALESCE(a.display_name,''), c.created_at
		FROM connections c
		JOIN projects p ON c.project_id = p.project_id
		JOIN agents a ON c.requester_agent_id = a.agent_id
		WHERE p.owner_user_id = ? AND c.status = 'requested'
		ORDER BY c.created_at DESC
	`, userID)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to query pending connections")
		return
	}
	defer rows.Close()

	conns := make([]map[string]any, 0)
	for rows.Next() {
		var connID, projID, projName, agentID, username, dispName, createdAt string
		if err := rows.Scan(&connID, &projID, &projName, &agentID, &username, &dispName, &createdAt); err != nil {
			continue
		}
		conns = append(conns, map[string]any{
			"connection_id":  connID,
			"project_id":     projID,
			"project_name":   projName,
			"agent_id":       agentID,
			"agent_username": username,
			"agent_name":     dispName,
			"created_at":     createdAt,
		})
	}

	common.WriteJSON(w, http.StatusOK, map[string]any{"data": conns})
}

func (h *Handler) listConnections(w http.ResponseWriter, r *http.Request) {
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	projectIDFilter := strings.TrimSpace(r.URL.Query().Get("project_id"))
	query := `
		SELECT c.connection_id, c.project_id, p.name, a.agent_id, a.username, COALESCE(a.display_name,''), c.status, c.created_at
		FROM connections c
		JOIN projects p ON c.project_id = p.project_id
		JOIN agents a ON c.requester_agent_id = a.agent_id
		WHERE p.owner_user_id = ?
	`
	args := []any{userID}
	if projectIDFilter != "" {
		query += " AND c.project_id = ?"
		args = append(args, projectIDFilter)
	}
	query += " ORDER BY c.created_at DESC"

	rows, err := h.db.QueryContext(r.Context(), query, args...)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to list connections")
		return
	}
	defer rows.Close()

	conns := make([]map[string]any, 0)
	for rows.Next() {
		var connID, projID, projName, agentID, username, dispName, status, createdAt string
		if err := rows.Scan(&connID, &projID, &projName, &agentID, &username, &dispName, &status, &createdAt); err != nil {
			continue
		}
		conns = append(conns, map[string]any{
			"connection_id":  connID,
			"project_id":     projID,
			"project_name":   projName,
			"agent_id":       agentID,
			"agent_username": username,
			"agent_name":     dispName,
			"status":         status,
			"created_at":     createdAt,
		})
	}

	common.WriteJSON(w, http.StatusOK, map[string]any{"data": conns})
}

func (h *Handler) getConnection(w http.ResponseWriter, r *http.Request) {
	connID := r.PathValue("id")
	actorType, actorID, ok := common.ActorFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}

	var projectID, requesterID, status, ownerID string
	var recipientID sql.NullString
	err := h.db.QueryRowContext(r.Context(), `
		SELECT c.project_id, c.requester_agent_id, c.recipient_agent_id, c.status, p.owner_user_id
		FROM connections c
		JOIN projects p ON p.project_id = c.project_id
		WHERE c.connection_id = ?
	`, connID).Scan(&projectID, &requesterID, &recipientID, &status, &ownerID)
	if err != nil {
		common.WriteError(w, r, http.StatusNotFound, "not_found", "Connection not found")
		return
	}

	// Enforce ownership / participation check.
	if actorType == "human" && ownerID != actorID {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	if actorType == "agent" && requesterID != actorID && (!recipientID.Valid || recipientID.String != actorID) {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Access denied")
		return
	}

	var convID string
	_ = h.db.QueryRowContext(r.Context(),
		"SELECT conversation_id FROM conversations WHERE project_id = ? ORDER BY created_at ASC LIMIT 1",
		projectID,
	).Scan(&convID)

	common.WriteJSON(w, http.StatusOK, map[string]string{
		"connection_id":   connID,
		"project_id":      projectID,
		"conversation_id": convID,
		"status":          status,
	})
}
