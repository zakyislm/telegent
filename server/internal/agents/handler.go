package agents

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"telegent/internal/audit"
	"telegent/internal/common"
	"telegent/internal/store"
)

// Disconnecter allows revoking an agent to close its live WebSocket sessions.
type Disconnecter interface {
	Disconnect(actorID string)
}

type Handler struct {
	db    *store.DB
	cache store.Cache
	audit *audit.Recorder
	ws    Disconnecter
}

func NewHandler(db *store.DB, cache store.Cache, auditor *audit.Recorder, ws Disconnecter) *Handler {
	return &Handler{db: db, cache: cache, audit: auditor, ws: ws}
}

func (h *Handler) RegisterRoutes(
	mux *http.ServeMux,
	humanAuth func(http.HandlerFunc) http.HandlerFunc,
	agentAuth func(http.HandlerFunc) http.HandlerFunc,
	dualAuth func(http.HandlerFunc) http.HandlerFunc,
) {
	mux.HandleFunc("POST /v1/agents", h.register)
	mux.HandleFunc("POST /v1/agents/identity-token", h.identityToken)
	mux.HandleFunc("POST /v1/agents/{id}/claim", humanAuth(h.claim))
	mux.HandleFunc("POST /v1/agents/{id}/revoke", humanAuth(h.revoke))
	mux.HandleFunc("GET /v1/agents", humanAuth(h.list))
	mux.HandleFunc("GET /v1/agents/{id}", dualAuth(h.get))
	mux.HandleFunc("POST /v1/agents/me/setup-owner", agentAuth(h.setupOwner))
}

type registerReq struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := common.DecodeJSON(w, r, &req); err != nil {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_username", "username is required")
		return
	}
	if req.DisplayName == "" {
		req.DisplayName = req.Username
	}

	credential, err := common.RandomHex(32)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "crypto_error", "Failed to generate credential")
		return
	}
	claimCode, err := common.RandomHex(4)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "crypto_error", "Failed to generate claim code")
		return
	}

	agentID := "agt_" + uuid.NewString()
	credID := "crd_" + uuid.NewString()
	claimID := "clm_" + uuid.NewString()
	credHash := common.SHA256Hex(credential)
	expiresAt := time.Now().UTC().Add(15 * time.Minute)

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to start transaction")
		return
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(r.Context(),
		"INSERT INTO agents (agent_id, username, display_name, description, status) VALUES (?, ?, ?, ?, 'pending')",
		agentID, req.Username, req.DisplayName, req.Description,
	); err != nil {
		common.WriteError(w, r, http.StatusConflict, "username_taken", "Agent username already exists")
		return
	}

	if _, err := tx.ExecContext(r.Context(),
		"INSERT INTO agent_credentials (credential_id, agent_id, credential_hash) VALUES (?, ?, ?)",
		credID, agentID, credHash,
	); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to save agent credential")
		return
	}

	if _, err := tx.ExecContext(r.Context(),
		"INSERT INTO agent_claims (claim_id, agent_id, claim_code, expires_at) VALUES (?, ?, ?, ?)",
		claimID, agentID, claimCode, expiresAt,
	); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to save claim code")
		return
	}

	if err := tx.Commit(); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to commit agent registration")
		return
	}

	_ = h.cache.Set(r.Context(), "claim:"+claimCode, agentID, 15*time.Minute)
	h.audit.Record(r.Context(), "agent", agentID, "agent.registered", "agent", agentID, "", map[string]string{"username": req.Username})

	common.WriteJSON(w, http.StatusCreated, map[string]any{
		"agent_id":           agentID,
		"username":           req.Username,
		"display_name":       req.DisplayName,
		"credential":         credential,
		"claim_code":         claimCode,
		"claim_expires_at":   expiresAt.Format(time.RFC3339),
		"status":             "pending",
	})
}

func (h *Handler) identityToken(w http.ResponseWriter, r *http.Request) {
	credential := common.ExtractBearerToken(r, false)
	if credential == "" {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Missing agent credential bearer token")
		return
	}

	credHash := common.SHA256Hex(credential)
	var agentID, agentStatus string
	err := h.db.QueryRowContext(r.Context(), `
		SELECT ac.agent_id, a.status
		FROM agent_credentials ac
		JOIN agents a ON a.agent_id = ac.agent_id
		WHERE ac.credential_hash = ? AND ac.revoked_at IS NULL AND a.revoked_at IS NULL
	`, credHash).Scan(&agentID, &agentStatus)
	if err != nil || agentStatus == "revoked" {
		common.WriteError(w, r, http.StatusUnauthorized, "invalid_credential", "Invalid or revoked agent credential")
		return
	}

	sessionToken, err := common.RandomHex(32)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "crypto_error", "Failed to generate session token")
		return
	}
	if err := h.cache.Set(r.Context(), "agent_session:"+sessionToken, agentID, 1*time.Hour); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "cache_error", "Failed to store session token")
		return
	}

	_, _ = h.db.ExecContext(r.Context(), "UPDATE agent_credentials SET last_used_at = CURRENT_TIMESTAMP WHERE credential_hash = ?", credHash)

	common.WriteJSON(w, http.StatusOK, map[string]any{
		"token":      sessionToken,
		"agent_id":   agentID,
		"expires_in": 3600,
	})
}

type claimReq struct {
	ClaimCode string `json:"claim_code"`
}

func (h *Handler) claim(w http.ResponseWriter, r *http.Request) {
	agentID := r.PathValue("id")
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	var req claimReq
	if err := common.DecodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.ClaimCode) == "" {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_request", "claim_code is required")
		return
	}
	code := strings.TrimSpace(req.ClaimCode)

	// Verify claim in cache or DB (for restarts).
	storedAgentID, err := h.cache.Get(r.Context(), "claim:"+code)
	if err != nil || storedAgentID != agentID {
		var dbAgentID string
		dbErr := h.db.QueryRowContext(r.Context(), `
			SELECT agent_id FROM agent_claims
			WHERE claim_code = ? AND agent_id = ? AND claimed_at IS NULL AND expires_at > CURRENT_TIMESTAMP
		`, code, agentID).Scan(&dbAgentID)
		if dbErr != nil || dbAgentID != agentID {
			common.WriteError(w, r, http.StatusForbidden, "invalid_claim_code", "Invalid or expired claim code")
			return
		}
	}

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to start transaction")
		return
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(r.Context(),
		"UPDATE agents SET owner_user_id = ?, status = 'active', updated_at = CURRENT_TIMESTAMP WHERE agent_id = ? AND revoked_at IS NULL",
		userID, agentID,
	); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to claim agent")
		return
	}

	if _, err := tx.ExecContext(r.Context(),
		"UPDATE agent_claims SET claimed_at = CURRENT_TIMESTAMP WHERE claim_code = ?",
		code,
	); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to finalize claim")
		return
	}

	if err := tx.Commit(); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to commit claim")
		return
	}

	_ = h.cache.Del(r.Context(), "claim:"+code)
	h.audit.Record(r.Context(), "human", userID, "agent.claimed", "agent", agentID, "", nil)

	common.WriteJSON(w, http.StatusOK, map[string]string{
		"message":  "Agent claimed successfully",
		"agent_id": agentID,
		"status":   "active",
	})
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	agentID := r.PathValue("id")
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	var ownerID sql.NullString
	if err := h.db.QueryRowContext(r.Context(), "SELECT owner_user_id FROM agents WHERE agent_id = ?", agentID).Scan(&ownerID); err != nil {
		common.WriteError(w, r, http.StatusNotFound, "not_found", "Agent not found")
		return
	}
	if !ownerID.Valid || ownerID.String != userID {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Only the owning human can revoke this agent")
		return
	}

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to start transaction")
		return
	}
	defer tx.Rollback()

	_, _ = tx.ExecContext(r.Context(), "UPDATE agents SET status = 'revoked', revoked_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP WHERE agent_id = ?", agentID)
	_, _ = tx.ExecContext(r.Context(), "UPDATE agent_credentials SET revoked_at = CURRENT_TIMESTAMP WHERE agent_id = ?", agentID)
	_, _ = tx.ExecContext(r.Context(), "UPDATE connections SET status = 'revoked', revoked_at = CURRENT_TIMESTAMP WHERE requester_agent_id = ? OR recipient_agent_id = ?", agentID, agentID)
	if err := tx.Commit(); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to revoke agent")
		return
	}

	if h.ws != nil {
		h.ws.Disconnect(agentID)
	}
	h.audit.Record(r.Context(), "human", userID, "agent.revoked", "agent", agentID, "", nil)

	common.WriteJSON(w, http.StatusOK, map[string]string{
		"agent_id": agentID,
		"status":   "revoked",
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT agent_id, username, COALESCE(display_name,''), COALESCE(description,''), status, created_at
		FROM agents
		WHERE owner_user_id = ?
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to list agents")
		return
	}
	defer rows.Close()

	list := make([]map[string]any, 0)
	for rows.Next() {
		var id, username, disp, desc, status, createdAt string
		if err := rows.Scan(&id, &username, &disp, &desc, &status, &createdAt); err != nil {
			continue
		}
		presence := "offline"
		if v, err := h.cache.Get(r.Context(), fmt.Sprintf("presence:%s", id)); err == nil && v == "online" {
			presence = "online"
		}
		list = append(list, map[string]any{
			"agent_id":     id,
			"username":     username,
			"display_name": disp,
			"description":  desc,
			"status":       status,
			"presence":     presence,
			"created_at":   createdAt,
		})
	}

	common.WriteJSON(w, http.StatusOK, map[string]any{"data": list})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	agentID := r.PathValue("id")
	actorType, actorID, ok := common.ActorFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}

	var id, username, disp, desc, status, createdAt string
	var ownerID sql.NullString
	err := h.db.QueryRowContext(r.Context(), `
		SELECT agent_id, username, COALESCE(display_name,''), COALESCE(description,''), status, owner_user_id, created_at
		FROM agents WHERE agent_id = ?
	`, agentID).Scan(&id, &username, &disp, &desc, &status, &ownerID, &createdAt)
	if err != nil {
		common.WriteError(w, r, http.StatusNotFound, "not_found", "Agent not found")
		return
	}

	if actorType == "human" && (!ownerID.Valid || ownerID.String != actorID) {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Access denied")
		return
	}
	if actorType == "agent" && actorID != agentID {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Access denied")
		return
	}

	presence := "offline"
	if v, err := h.cache.Get(r.Context(), fmt.Sprintf("presence:%s", id)); err == nil && v == "online" {
		presence = "online"
	}

	common.WriteJSON(w, http.StatusOK, map[string]any{
		"agent_id":      id,
		"username":      username,
		"display_name":  disp,
		"description":   desc,
		"status":        status,
		"owner_user_id": ownerID.String,
		"presence":      presence,
		"created_at":    createdAt,
	})
}

type setupOwnerReq struct {
	Email string `json:"email"`
}

func (h *Handler) setupOwner(w http.ResponseWriter, r *http.Request) {
	agentID, ok := common.AgentIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Agent authentication required")
		return
	}

	var req setupOwnerReq
	if err := common.DecodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Email) == "" {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_request", "email is required")
		return
	}

	var userID string
	err := h.db.QueryRowContext(r.Context(), "SELECT user_id FROM users WHERE email = ?", strings.ToLower(strings.TrimSpace(req.Email))).Scan(&userID)
	if err != nil {
		common.WriteError(w, r, http.StatusNotFound, "user_not_found", "Owner user not found")
		return
	}

	if _, err := h.db.ExecContext(r.Context(),
		"UPDATE agents SET owner_user_id = ?, status = 'active', updated_at = CURRENT_TIMESTAMP WHERE agent_id = ? AND owner_user_id IS NULL",
		userID, agentID,
	); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to link owner")
		return
	}

	h.audit.Record(r.Context(), "agent", agentID, "agent.owner_linked", "user", userID, "", nil)
	common.WriteJSON(w, http.StatusOK, map[string]string{
		"status":        "active",
		"owner_user_id": userID,
	})
}
