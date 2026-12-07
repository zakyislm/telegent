package audit

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"telegent/internal/common"
	"telegent/internal/store"
)

// Event represents an immutable governance audit log record.
type Event struct {
	AuditID    string          `json:"audit_id"`
	ActorType  string          `json:"actor_type"`
	ActorID    string          `json:"actor_id"`
	Action     string          `json:"action"`
	TargetType string          `json:"target_type,omitempty"`
	TargetID   string          `json:"target_id,omitempty"`
	ProjectID  string          `json:"project_id,omitempty"`
	RequestID  string          `json:"request_id,omitempty"`
	Metadata   json.RawMessage `json:"metadata,omitempty"`
	CreatedAt  string          `json:"created_at"`
}

// Recorder persists audit events and serves owner-scoped audit queries.
type Recorder struct {
	db *store.DB
}

func NewRecorder(db *store.DB) *Recorder {
	return &Recorder{db: db}
}

// Record inserts an audit event into audit_events. Errors are logged rather than breaking
// the caller's critical path.
func (rec *Recorder) Record(ctx context.Context, actorType, actorID, action, targetType, targetID, projectID string, metadata any) {
	if rec == nil || rec.db == nil {
		return
	}
	metaJSON := "{}"
	if metadata != nil {
		if b, err := json.Marshal(metadata); err == nil {
			metaJSON = string(b)
		}
	}
	auditID := "aud_" + uuid.NewString()
	reqID := common.RequestIDFromContext(ctx)
	_, err := rec.db.ExecContext(ctx, `
		INSERT INTO audit_events (audit_id, actor_type, actor_id, action, target_type, target_id, project_id, request_id, metadata)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, auditID, actorType, actorID, action, targetType, targetID, projectID, reqID, metaJSON)
	if err != nil {
		log.Printf("audit: failed to record %s: %v", action, err)
	}
}

func (rec *Recorder) RegisterRoutes(mux *http.ServeMux, humanAuth func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /v1/audit", humanAuth(rec.listEvents))
}

func (rec *Recorder) listEvents(w http.ResponseWriter, r *http.Request) {
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Human authentication required")
		return
	}

	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	projectFilter := r.URL.Query().Get("project_id")

	var (
		query string
		args  []any
	)

	if projectFilter != "" {
		// Verify human is a member/owner of this project.
		var count int
		if err := rec.db.QueryRowContext(r.Context(), `
			SELECT COUNT(*) FROM projects p
			LEFT JOIN project_members pm ON pm.project_id = p.project_id AND pm.member_type = 'human' AND pm.member_id = ?
			WHERE p.project_id = ? AND (p.owner_user_id = ? OR pm.member_id IS NOT NULL)
		`, userID, projectFilter, userID).Scan(&count); err != nil || count == 0 {
			common.WriteError(w, r, http.StatusForbidden, "forbidden", "Access denied to project audit trail")
			return
		}
		query = `
			SELECT audit_id, actor_type, actor_id, action, COALESCE(target_type,''), COALESCE(target_id,''),
			       COALESCE(project_id,''), COALESCE(request_id,''), COALESCE(metadata,'{}'), created_at
			FROM audit_events
			WHERE project_id = ?
			ORDER BY created_at DESC, rowid DESC
			LIMIT ?
		`
		args = []any{projectFilter, limit}
	} else {
		query = `
			SELECT DISTINCT a.audit_id, a.actor_type, a.actor_id, a.action, COALESCE(a.target_type,''), COALESCE(a.target_id,''),
			       COALESCE(a.project_id,''), COALESCE(a.request_id,''), COALESCE(a.metadata,'{}'), a.created_at
			FROM audit_events a
			WHERE a.actor_id = ?
			   OR a.project_id IN (
			       SELECT project_id FROM projects WHERE owner_user_id = ?
			       UNION
			       SELECT project_id FROM project_members WHERE member_type = 'human' AND member_id = ?
			   )
			   OR a.target_id IN (SELECT agent_id FROM agents WHERE owner_user_id = ?)
			ORDER BY a.created_at DESC
			LIMIT ?
		`
		args = []any{userID, userID, userID, userID, limit}
	}

	rows, err := rec.db.QueryContext(r.Context(), query, args...)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to query audit events")
		return
	}
	defer rows.Close()

	events := make([]Event, 0)
	for rows.Next() {
		var ev Event
		var metaStr string
		if err := rows.Scan(
			&ev.AuditID, &ev.ActorType, &ev.ActorID, &ev.Action,
			&ev.TargetType, &ev.TargetID, &ev.ProjectID, &ev.RequestID,
			&metaStr, &ev.CreatedAt,
		); err != nil {
			continue
		}
		ev.Metadata = json.RawMessage(metaStr)
		events = append(events, ev)
	}

	common.WriteJSON(w, http.StatusOK, map[string]any{"data": events})
}
