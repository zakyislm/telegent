package projects

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"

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

// RegisterRoutes expects humanAuth middleware
func (h *Handler) RegisterRoutes(mux *http.ServeMux, humanAuth func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /v1/projects", humanAuth(h.createProject))
	mux.HandleFunc("POST /v1/projects/{id}/invites", humanAuth(h.createInvite))
	mux.HandleFunc("GET /v1/projects/my-invites", humanAuth(h.getMyInvites))
}

type createProjectReq struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (h *Handler) createProject(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value("user_id").(string)

	var req createProjectReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	projectID := "prj_" + uuid.New().String()

	tx, err := h.db.Begin()
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	_, err = tx.Exec("INSERT INTO projects (project_id, owner_user_id, name, description) VALUES (?, ?, ?, ?)",
		projectID, userID, req.Name, req.Description)
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}

	_, err = tx.Exec("INSERT INTO project_members (project_id, member_type, member_id, role) VALUES (?, 'human', ?, 'owner')",
		projectID, userID)
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}

	if err := tx.Commit(); err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"project_id": projectID})
}

func (h *Handler) createInvite(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	userID := r.Context().Value("user_id").(string)

	// Validate ownership
	var ownerID string
	err := h.db.QueryRow("SELECT owner_user_id FROM projects WHERE project_id = ?", projectID).Scan(&ownerID)
	if err != nil || ownerID != userID {
		http.Error(w, "Unauthorized or project not found", http.StatusForbidden)
		return
	}

	inviteBytes := make([]byte, 3)
	rand.Read(inviteBytes)
	inviteCode := hex.EncodeToString(inviteBytes)[:5] // 5 chars
	inviteID := "inv_" + uuid.New().String()
	
	expiresAt := time.Now().Add(15 * time.Minute)
	
	_, err = h.db.Exec("INSERT INTO project_invites (invite_id, project_id, invite_hash, created_by, expires_at) VALUES (?, ?, ?, ?, ?)",
		inviteID, projectID, inviteCode, userID, expiresAt)
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{
		"invite_id":   inviteID,
		"invite_code": inviteCode,
	})
}

// getMyInvites returns all valid invites for projects owned by the user
func (h *Handler) getMyInvites(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value("user_id").(string)

	rows, err := h.db.Query(`
		SELECT i.invite_hash, p.name 
		FROM project_invites i
		JOIN projects p ON i.project_id = p.project_id
		WHERE p.owner_user_id = ? AND i.expires_at > CURRENT_TIMESTAMP
	`, userID)
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type InviteInfo struct {
		InviteCode  string `json:"invite_code"`
		ProjectName string `json:"project_name"`
	}

	var invites []InviteInfo
	for rows.Next() {
		var i InviteInfo
		if err := rows.Scan(&i.InviteCode, &i.ProjectName); err != nil {
			continue
		}
		invites = append(invites, i)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"data": invites})
}
