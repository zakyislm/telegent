package projects

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"telegent/internal/audit"
	"telegent/internal/common"
	"telegent/internal/store"
)

type Handler struct {
	db    *store.DB
	cache store.Cache
	audit *audit.Recorder
}

func NewHandler(db *store.DB, cache store.Cache, auditor *audit.Recorder) *Handler {
	return &Handler{db: db, cache: cache, audit: auditor}
}

func (h *Handler) RegisterRoutes(
	mux *http.ServeMux,
	humanAuth func(http.HandlerFunc) http.HandlerFunc,
	dualAuth func(http.HandlerFunc) http.HandlerFunc,
) {
	mux.HandleFunc("POST /v1/projects", humanAuth(h.createProject))
	mux.HandleFunc("GET /v1/projects", humanAuth(h.listProjects))
	mux.HandleFunc("POST /v1/projects/join", humanAuth(h.joinProject))
	mux.HandleFunc("GET /v1/projects/my-invites", humanAuth(h.getMyInvites))
	mux.HandleFunc("GET /v1/projects/{id}", humanAuth(h.getProject))
	mux.HandleFunc("GET /v1/projects/{id}/conversation", dualAuth(h.getProjectConversation))
	mux.HandleFunc("POST /v1/projects/{id}/invites", humanAuth(h.createInvite))
}

type createProjectReq struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (h *Handler) createProject(w http.ResponseWriter, r *http.Request) {
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	var req createProjectReq
	if err := common.DecodeJSON(w, r, &req); err != nil {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_name", "Project name is required")
		return
	}

	projectID := "prj_" + uuid.NewString()
	convID := "cnv_" + uuid.NewString()

	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to start transaction")
		return
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(r.Context(),
		"INSERT INTO projects (project_id, owner_user_id, name, description) VALUES (?, ?, ?, ?)",
		projectID, userID, req.Name, req.Description,
	); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to create project")
		return
	}

	if _, err := tx.ExecContext(r.Context(),
		"INSERT INTO project_members (project_id, member_type, member_id, role) VALUES (?, 'human', ?, 'owner')",
		projectID, userID,
	); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to add project owner")
		return
	}

	if _, err := tx.ExecContext(r.Context(),
		"INSERT INTO conversations (conversation_id, project_id) VALUES (?, ?)",
		convID, projectID,
	); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to create default conversation")
		return
	}

	if err := tx.Commit(); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to commit project")
		return
	}

	h.audit.Record(r.Context(), "human", userID, "project.created", "project", projectID, projectID, map[string]string{"name": req.Name})

	common.WriteJSON(w, http.StatusCreated, map[string]string{
		"project_id":      projectID,
		"conversation_id": convID,
		"name":            req.Name,
		"description":     req.Description,
	})
}

func (h *Handler) listProjects(w http.ResponseWriter, r *http.Request) {
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT p.project_id, p.name, COALESCE(p.description,''), p.owner_user_id, pm.role, p.created_at,
		       COALESCE((SELECT conversation_id FROM conversations c WHERE c.project_id = p.project_id ORDER BY c.created_at ASC LIMIT 1), '')
		FROM projects p
		JOIN project_members pm ON pm.project_id = p.project_id
		WHERE pm.member_type = 'human' AND pm.member_id = ?
		ORDER BY p.created_at DESC
	`, userID)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to list projects")
		return
	}
	defer rows.Close()

	list := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, desc, ownerID, role, createdAt, convID string
		if err := rows.Scan(&id, &name, &desc, &ownerID, &role, &createdAt, &convID); err != nil {
			continue
		}
		list = append(list, map[string]any{
			"project_id":      id,
			"name":            name,
			"description":     desc,
			"owner_user_id":   ownerID,
			"role":            role,
			"is_owner":        ownerID == userID,
			"conversation_id": convID,
			"created_at":      createdAt,
		})
	}

	common.WriteJSON(w, http.StatusOK, map[string]any{"data": list})
}

func (h *Handler) getProject(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	var name, desc, ownerID, role, createdAt string
	err := h.db.QueryRowContext(r.Context(), `
		SELECT p.name, COALESCE(p.description,''), p.owner_user_id, pm.role, p.created_at
		FROM projects p
		JOIN project_members pm ON pm.project_id = p.project_id AND pm.member_type = 'human' AND pm.member_id = ?
		WHERE p.project_id = ?
	`, userID, projectID).Scan(&name, &desc, &ownerID, &role, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		common.WriteError(w, r, http.StatusNotFound, "not_found", "Project not found or access denied")
		return
	} else if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to load project")
		return
	}

	convID, _ := h.ensureDefaultConversation(r.Context(), projectID)

	// Load connected agents in this project.
	agentRows, _ := h.db.QueryContext(r.Context(), `
		SELECT a.agent_id, a.username, COALESCE(a.display_name,''), a.status, pm.role
		FROM project_members pm
		JOIN agents a ON a.agent_id = pm.member_id
		WHERE pm.project_id = ? AND pm.member_type = 'agent'
	`, projectID)
	agentsList := make([]map[string]any, 0)
	if agentRows != nil {
		defer agentRows.Close()
		for agentRows.Next() {
			var aid, uname, dname, astatus, arole string
			if err := agentRows.Scan(&aid, &uname, &dname, &astatus, &arole); err == nil {
				presence := "offline"
				if v, err := h.cache.Get(r.Context(), "presence:"+aid); err == nil && v == "online" {
					presence = "online"
				}
				agentsList = append(agentsList, map[string]any{
					"agent_id":     aid,
					"username":     uname,
					"display_name": dname,
					"status":       astatus,
					"role":         arole,
					"presence":     presence,
				})
			}
		}
	}

	common.WriteJSON(w, http.StatusOK, map[string]any{
		"project_id":      projectID,
		"name":            name,
		"description":     desc,
		"owner_user_id":   ownerID,
		"role":            role,
		"is_owner":        ownerID == userID,
		"conversation_id": convID,
		"agents":          agentsList,
		"created_at":      createdAt,
	})
}

func (h *Handler) getProjectConversation(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	actorType, actorID, ok := common.ActorFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}

	var memberCount int
	if actorType == "human" {
		_ = h.db.QueryRowContext(r.Context(),
			"SELECT COUNT(*) FROM project_members WHERE project_id = ? AND member_type = 'human' AND member_id = ?",
			projectID, actorID,
		).Scan(&memberCount)
	} else {
		_ = h.db.QueryRowContext(r.Context(),
			"SELECT COUNT(*) FROM project_members WHERE project_id = ? AND member_type = 'agent' AND member_id = ?",
			projectID, actorID,
		).Scan(&memberCount)
	}
	if memberCount == 0 {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Not a member of this project")
		return
	}

	convID, err := h.ensureDefaultConversation(r.Context(), projectID)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to get conversation")
		return
	}

	common.WriteJSON(w, http.StatusOK, map[string]string{
		"project_id":      projectID,
		"conversation_id": convID,
	})
}

func (h *Handler) ensureDefaultConversation(ctx context.Context, projectID string) (string, error) {
	var convID string
	err := h.db.QueryRowContext(ctx,
		"SELECT conversation_id FROM conversations WHERE project_id = ? ORDER BY created_at ASC LIMIT 1",
		projectID,
	).Scan(&convID)
	if err == nil && convID != "" {
		return convID, nil
	}
	convID = "cnv_" + uuid.NewString()
	if _, err := h.db.ExecContext(ctx, "INSERT INTO conversations (conversation_id, project_id) VALUES (?, ?)", convID, projectID); err != nil {
		return "", err
	}
	return convID, nil
}

type createInviteReq struct {
	TTLMinutes int `json:"ttl_minutes"`
}

func (h *Handler) createInvite(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	var ownerID string
	err := h.db.QueryRowContext(r.Context(), "SELECT owner_user_id FROM projects WHERE project_id = ?", projectID).Scan(&ownerID)
	if err != nil || ownerID != userID {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Only the project owner can generate invite codes")
		return
	}

	ttlMins := 15
	if r.Body != nil {
		var req createInviteReq
		if err := common.DecodeJSON(w, r, &req); err == nil && req.TTLMinutes >= 5 && req.TTLMinutes <= 1440 {
			ttlMins = req.TTLMinutes
		}
	}

	inviteCode, err := common.RandomHex(4) // 8-char hex code
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "crypto_error", "Failed to generate invite code")
		return
	}
	inviteID := "inv_" + uuid.NewString()
	inviteHash := common.SHA256Hex(inviteCode)
	expiresAt := time.Now().UTC().Add(time.Duration(ttlMins) * time.Minute)

	if _, err := h.db.ExecContext(r.Context(),
		"INSERT INTO project_invites (invite_id, project_id, invite_hash, created_by, expires_at) VALUES (?, ?, ?, ?, ?)",
		inviteID, projectID, inviteHash, userID, expiresAt,
	); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to create invite")
		return
	}

	h.audit.Record(r.Context(), "human", userID, "project.invite_created", "invite", inviteID, projectID, map[string]any{"ttl_minutes": ttlMins})

	common.WriteJSON(w, http.StatusCreated, map[string]any{
		"invite_id":   inviteID,
		"invite_code": inviteCode,
		"expires_at":  expiresAt.Format(time.RFC3339),
	})
}

type joinProjectReq struct {
	InviteCode string `json:"invite_code"`
}

func (h *Handler) joinProject(w http.ResponseWriter, r *http.Request) {
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	var req joinProjectReq
	if err := common.DecodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.InviteCode) == "" {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_request", "invite_code is required")
		return
	}

	code := strings.TrimSpace(req.InviteCode)
	codeHash := common.SHA256Hex(code)

	var inviteID, projectID string
	err := h.db.QueryRowContext(r.Context(), `
		SELECT invite_id, project_id FROM project_invites
		WHERE (invite_hash = ? OR invite_hash = ?) AND used_at IS NULL AND expires_at > CURRENT_TIMESTAMP
		LIMIT 1
	`, codeHash, code).Scan(&inviteID, &projectID)
	if err != nil {
		common.WriteError(w, r, http.StatusForbidden, "invalid_invite", "Invalid, used, or expired invite code")
		return
	}

	_, err = h.db.ExecContext(r.Context(), `
		INSERT OR IGNORE INTO project_members (project_id, member_type, member_id, role)
		VALUES (?, 'human', ?, 'member')
	`, projectID, userID)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to join project")
		return
	}

	_, _ = h.db.ExecContext(r.Context(), "UPDATE project_invites SET used_at = CURRENT_TIMESTAMP WHERE invite_id = ?", inviteID)
	convID, _ := h.ensureDefaultConversation(r.Context(), projectID)

	h.audit.Record(r.Context(), "human", userID, "project.joined", "project", projectID, projectID, nil)

	common.WriteJSON(w, http.StatusOK, map[string]string{
		"project_id":      projectID,
		"conversation_id": convID,
		"status":          "joined",
	})
}

func (h *Handler) getMyInvites(w http.ResponseWriter, r *http.Request) {
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT i.invite_id, i.project_id, p.name, i.expires_at, i.used_at
		FROM project_invites i
		JOIN projects p ON i.project_id = p.project_id
		WHERE i.created_by = ? AND i.expires_at > CURRENT_TIMESTAMP AND i.used_at IS NULL
		ORDER BY i.expires_at DESC
	`, userID)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to load invites")
		return
	}
	defer rows.Close()

	invites := make([]map[string]any, 0)
	for rows.Next() {
		var invID, projID, projName, expiresAt string
		var usedAt sql.NullString
		if err := rows.Scan(&invID, &projID, &projName, &expiresAt, &usedAt); err != nil {
			continue
		}
		invites = append(invites, map[string]any{
			"invite_id":    invID,
			"project_id":   projID,
			"project_name": projName,
			"expires_at":   expiresAt,
		})
	}

	common.WriteJSON(w, http.StatusOK, map[string]any{"data": invites})
}
