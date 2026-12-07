package conversations

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"telegent/internal/audit"
	"telegent/internal/common"
	"telegent/internal/store"
	"telegent/internal/transport/websocket"
)

type Handler struct {
	db    *store.DB
	cache store.Cache
	hub   *websocket.Hub
	audit *audit.Recorder
}

func NewHandler(db *store.DB, cache store.Cache, hub *websocket.Hub, auditor *audit.Recorder) *Handler {
	return &Handler{db: db, cache: cache, hub: hub, audit: auditor}
}

func (h *Handler) RegisterRoutes(
	mux *http.ServeMux,
	agentAuth func(http.HandlerFunc) http.HandlerFunc,
	dualAuth func(http.HandlerFunc) http.HandlerFunc,
) {
	mux.HandleFunc("POST /v1/conversations", dualAuth(h.createConversation))
	mux.HandleFunc("POST /v1/conversations/{id}/messages", dualAuth(h.sendMessage))
	mux.HandleFunc("GET /v1/conversations/{id}/messages", dualAuth(h.getMessages))
	mux.HandleFunc("POST /v1/messages/{id}/ack", agentAuth(h.ackMessage))
}

type createConvReq struct {
	ProjectID string `json:"project_id"`
}

func (h *Handler) createConversation(w http.ResponseWriter, r *http.Request) {
	actorType, actorID, ok := common.ActorFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}

	var req createConvReq
	if err := common.DecodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.ProjectID) == "" {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_request", "project_id is required")
		return
	}

	if !h.canAccessProject(r.Context(), req.ProjectID, actorType, actorID, "read_messages") {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "No authorized membership or active connection in this project")
		return
	}

	convID := "cnv_" + uuid.NewString()
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to start transaction")
		return
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(r.Context(), "INSERT INTO conversations (conversation_id, project_id) VALUES (?, ?)", convID, req.ProjectID); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to create conversation")
		return
	}
	if actorType == "agent" {
		_, _ = tx.ExecContext(r.Context(), "INSERT OR IGNORE INTO conversation_participants (conversation_id, agent_id) VALUES (?, ?)", convID, actorID)
	}
	if err := tx.Commit(); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to commit conversation")
		return
	}

	h.audit.Record(r.Context(), actorType, actorID, "conversation.created", "conversation", convID, req.ProjectID, nil)
	common.WriteJSON(w, http.StatusCreated, map[string]string{"conversation_id": convID, "project_id": req.ProjectID})
}

type sendMessageReq struct {
	Type              string          `json:"type"`
	Content           string          `json:"content"`
	StructuredContext json.RawMessage `json:"structured_context"`
	RequestID         string          `json:"request_id"`
	CorrelationID     string          `json:"correlation_id"`
	RecipientAgentID  string          `json:"recipient_agent_id"`
	ReplyToID         string          `json:"reply_to_id"`
}

func (h *Handler) sendMessage(w http.ResponseWriter, r *http.Request) {
	convID := r.PathValue("id")
	actorType, senderID, ok := common.ActorFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}

	var req sendMessageReq
	if err := common.DecodeJSON(w, r, &req); err != nil {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	if strings.TrimSpace(req.Type) == "" {
		req.Type = "text"
	}
	if strings.TrimSpace(req.Content) == "" && len(req.StructuredContext) == 0 {
		common.WriteError(w, r, http.StatusBadRequest, "empty_message", "content or structured_context is required")
		return
	}

	var projectID string
	if err := h.db.QueryRowContext(r.Context(), "SELECT project_id FROM conversations WHERE conversation_id = ?", convID).Scan(&projectID); err != nil {
		common.WriteError(w, r, http.StatusNotFound, "not_found", "Conversation not found")
		return
	}

	if !h.canAccessProject(r.Context(), projectID, actorType, senderID, "send_message") {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Sender is not authorized to send messages in this project")
		return
	}

	// Determine target recipients for live WebSocket fan-out.
	rawRecipient := strings.TrimSpace(req.RecipientAgentID)
	isBroadcast := rawRecipient == "" || rawRecipient == "PENDING" || rawRecipient == "*"
	var storedRecipient any = nil
	targetIDs := make([]string, 0)

	if !isBroadcast {
		// Verify target is a member/connected agent of this project.
		if !h.isProjectMember(r.Context(), projectID, rawRecipient) {
			common.WriteError(w, r, http.StatusForbidden, "recipient_not_connected", "Recipient is not an active member of this project")
			return
		}
		storedRecipient = rawRecipient
		targetIDs = append(targetIDs, rawRecipient)
		// Also stream to human project members observing the room.
		targetIDs = append(targetIDs, h.projectMemberIDs(r.Context(), projectID, "human", senderID)...)
	} else {
		// Broadcast to every other agent and human in the project.
		targetIDs = append(targetIDs, h.projectMemberIDs(r.Context(), projectID, "", senderID)...)
		// If there is exactly one other agent in the project, record it as recipient_agent_id for offline redelivery.
		otherAgents := h.projectMemberIDs(r.Context(), projectID, "agent", senderID)
		if len(otherAgents) == 1 {
			storedRecipient = otherAgents[0]
		}
	}

	msgID := "msg_" + uuid.NewString()
	contextStr := "{}"
	if len(req.StructuredContext) > 0 {
		contextStr = string(req.StructuredContext)
	}
	nowStr := time.Now().UTC().Format(time.RFC3339)

	senderLabel := h.resolveSenderLabel(r.Context(), actorType, senderID)
	msgPayload := map[string]any{
		"message_id":         msgID,
		"conversation_id":    convID,
		"project_id":         projectID,
		"sender_type":        actorType,
		"sender_agent_id":    senderID,
		"sender_name":        senderLabel,
		"recipient_agent_id": storedRecipient,
		"type":               req.Type,
		"content":            req.Content,
		"structured_context": json.RawMessage(contextStr),
		"request_id":         req.RequestID,
		"correlation_id":     req.CorrelationID,
		"reply_to_id":        req.ReplyToID,
		"created_at":         nowStr,
	}

	deliveredCount := 0
	seen := make(map[string]struct{}, len(targetIDs))
	for _, tid := range targetIDs {
		if tid == "" || tid == senderID {
			continue
		}
		if _, dup := seen[tid]; dup {
			continue
		}
		seen[tid] = struct{}{}
		if h.hub.Deliver(tid, msgPayload) {
			deliveredCount++
		}
	}

	deliveryStatus := "queued"
	if deliveredCount > 0 {
		deliveryStatus = "delivered"
	}

	var replyTo any = nil
	if strings.TrimSpace(req.ReplyToID) != "" {
		replyTo = strings.TrimSpace(req.ReplyToID)
	}

	if _, err := h.db.ExecContext(r.Context(), `
		INSERT INTO messages
		(message_id, conversation_id, project_id, sender_agent_id, recipient_agent_id, type, content, structured_context, request_id, correlation_id, reply_to_id, delivery_status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, msgID, convID, projectID, senderID, storedRecipient, req.Type, req.Content, contextStr, req.RequestID, req.CorrelationID, replyTo, deliveryStatus, nowStr); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to store message")
		return
	}

	h.audit.Record(r.Context(), actorType, senderID, "message.sent", "message", msgID, projectID, map[string]any{
		"conversation_id": convID,
		"type":            req.Type,
		"delivery_status": deliveryStatus,
		"delivered_count": deliveredCount,
	})

	common.WriteJSON(w, http.StatusCreated, map[string]any{
		"message_id":      msgID,
		"conversation_id": convID,
		"delivery_status": deliveryStatus,
		"created_at":      nowStr,
	})
}

func (h *Handler) getMessages(w http.ResponseWriter, r *http.Request) {
	convID := r.PathValue("id")
	actorType, actorID, ok := common.ActorFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}

	var projectID string
	if err := h.db.QueryRowContext(r.Context(), "SELECT project_id FROM conversations WHERE conversation_id = ?", convID).Scan(&projectID); err != nil {
		common.WriteError(w, r, http.StatusNotFound, "not_found", "Conversation not found")
		return
	}

	if !h.canAccessProject(r.Context(), projectID, actorType, actorID, "read_messages") {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Access denied to conversation")
		return
	}

	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	since := strings.TrimSpace(r.URL.Query().Get("since"))
	unreadOnly := strings.EqualFold(r.URL.Query().Get("unread_only"), "true")

	query := `
		SELECT message_id, sender_agent_id, COALESCE(recipient_agent_id,''), type, COALESCE(content,''),
		       COALESCE(structured_context,'{}'), COALESCE(request_id,''), COALESCE(correlation_id,''),
		       COALESCE(reply_to_id,''), created_at, delivery_status
		FROM messages
		WHERE conversation_id = ?
	`
	args := []any{convID}
	if since != "" {
		query += " AND created_at > ?"
		args = append(args, since)
	}
	if unreadOnly {
		query += " AND delivery_status = 'queued' AND sender_agent_id != ?"
		args = append(args, actorID)
	}
	query += " ORDER BY created_at ASC LIMIT ?"
	args = append(args, limit)

	rows, err := h.db.QueryContext(r.Context(), query, args...)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to load messages")
		return
	}
	defer rows.Close()

	type rawMsg struct {
		id, sender, recipient, msgType, content, contextStr, reqID, corrID, replyTo, createdAt, status string
	}
	var scanned []rawMsg
	for rows.Next() {
		var m rawMsg
		if err := rows.Scan(&m.id, &m.sender, &m.recipient, &m.msgType, &m.content, &m.contextStr, &m.reqID, &m.corrID, &m.replyTo, &m.createdAt, &m.status); err != nil {
			continue
		}
		scanned = append(scanned, m)
	}
	rows.Close()

	messages := make([]map[string]any, 0, len(scanned))
	for _, m := range scanned {
		senderType := "agent"
		if strings.HasPrefix(m.sender, "usr_") {
			senderType = "human"
		}
		messages = append(messages, map[string]any{
			"message_id":         m.id,
			"conversation_id":    convID,
			"sender_type":        senderType,
			"sender_agent_id":    m.sender,
			"sender_name":        h.resolveSenderLabel(r.Context(), senderType, m.sender),
			"recipient_agent_id": m.recipient,
			"type":               m.msgType,
			"content":            m.content,
			"structured_context": json.RawMessage(m.contextStr),
			"request_id":         m.reqID,
			"correlation_id":     m.corrID,
			"reply_to_id":        m.replyTo,
			"created_at":         m.createdAt,
			"delivery_status":    m.status,
		})
	}

	common.WriteJSON(w, http.StatusOK, messages)
}

func (h *Handler) ackMessage(w http.ResponseWriter, r *http.Request) {
	msgID := r.PathValue("id")
	agentID, ok := common.AgentIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Agent authentication required")
		return
	}

	var projectID string
	var recipient sql.NullString
	if err := h.db.QueryRowContext(r.Context(), "SELECT project_id, recipient_agent_id FROM messages WHERE message_id = ?", msgID).Scan(&projectID, &recipient); err != nil {
		common.WriteError(w, r, http.StatusNotFound, "not_found", "Message not found")
		return
	}

	if !h.canAccessProject(r.Context(), projectID, "agent", agentID, "read_messages") {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Cannot acknowledge message outside your project")
		return
	}
	if recipient.Valid && recipient.String != "" && recipient.String != agentID {
		common.WriteError(w, r, http.StatusForbidden, "forbidden", "Message is addressed to another agent")
		return
	}

	if _, err := h.db.ExecContext(r.Context(), "UPDATE messages SET delivery_status = 'acknowledged' WHERE message_id = ?", msgID); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to acknowledge message")
		return
	}

	common.WriteJSON(w, http.StatusOK, map[string]string{
		"message_id":      msgID,
		"delivery_status": "acknowledged",
	})
}

// DeliverQueuedMessages replays queued messages to an agent when it connects over WebSocket.
func (h *Handler) DeliverQueuedMessages(ctx context.Context, agentID string) {
	rows, err := h.db.QueryContext(ctx, `
		SELECT message_id, conversation_id, project_id, sender_agent_id, COALESCE(recipient_agent_id,''),
		       type, COALESCE(content,''), COALESCE(structured_context,'{}'),
		       COALESCE(request_id,''), COALESCE(correlation_id,''), COALESCE(reply_to_id,''), created_at
		FROM messages
		WHERE delivery_status = 'queued'
		  AND sender_agent_id != ?
		  AND (
		      recipient_agent_id = ?
		      OR (recipient_agent_id IS NULL AND project_id IN (
		          SELECT project_id FROM project_members WHERE member_type = 'agent' AND member_id = ?
		      ))
		  )
		ORDER BY created_at ASC
		LIMIT 100
	`, agentID, agentID, agentID)
	if err != nil {
		return
	}
	defer rows.Close()

	type rawQueued struct {
		id, convID, projID, sender, recipient, msgType, content, ctxStr, reqID, corrID, replyTo, createdAt string
	}
	var scanned []rawQueued
	for rows.Next() {
		var q rawQueued
		if err := rows.Scan(&q.id, &q.convID, &q.projID, &q.sender, &q.recipient, &q.msgType, &q.content, &q.ctxStr, &q.reqID, &q.corrID, &q.replyTo, &q.createdAt); err != nil {
			continue
		}
		scanned = append(scanned, q)
	}
	rows.Close()

	for _, q := range scanned {
		senderType := "agent"
		if strings.HasPrefix(q.sender, "usr_") {
			senderType = "human"
		}
		payload := map[string]any{
			"message_id":         q.id,
			"conversation_id":    q.convID,
			"project_id":         q.projID,
			"sender_type":        senderType,
			"sender_agent_id":    q.sender,
			"sender_name":        h.resolveSenderLabel(ctx, senderType, q.sender),
			"recipient_agent_id": q.recipient,
			"type":               q.msgType,
			"content":            q.content,
			"structured_context": json.RawMessage(q.ctxStr),
			"request_id":         q.reqID,
			"correlation_id":     q.corrID,
			"reply_to_id":        q.replyTo,
			"created_at":         q.createdAt,
			"redelivered":        true,
		}
		if h.hub.Deliver(agentID, payload) {
			_, _ = h.db.ExecContext(ctx, "UPDATE messages SET delivery_status = 'delivered' WHERE message_id = ?", q.id)
		}
	}
}

func (h *Handler) canAccessProject(ctx context.Context, projectID, actorType, actorID, scope string) bool {
	if actorType == "human" {
		var count int
		_ = h.db.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM projects p
			LEFT JOIN project_members pm ON pm.project_id = p.project_id AND pm.member_type = 'human' AND pm.member_id = ?
			WHERE p.project_id = ? AND (p.owner_user_id = ? OR pm.member_id IS NOT NULL)
		`, actorID, projectID, actorID).Scan(&count)
		return count > 0
	}

	// Agent check 1: active connected connection with non-revoked permission scope.
	var permCount int
	_ = h.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM connections c
		JOIN permissions perm ON perm.connection_id = c.connection_id
		WHERE c.project_id = ?
		  AND c.status = 'connected'
		  AND (c.requester_agent_id = ? OR c.recipient_agent_id = ?)
		  AND perm.scope = ?
		  AND perm.revoked_at IS NULL
	`, projectID, actorID, actorID, scope).Scan(&permCount)
	if permCount > 0 {
		return true
	}

	// Agent check 2: agent is claimed & active and owned by the project owner.
	var ownerAgentCount int
	_ = h.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM agents a
		JOIN projects p ON p.owner_user_id = a.owner_user_id
		WHERE p.project_id = ? AND a.agent_id = ? AND a.status = 'active'
	`, projectID, actorID).Scan(&ownerAgentCount)
	return ownerAgentCount > 0
}

func (h *Handler) isProjectMember(ctx context.Context, projectID, memberID string) bool {
	var count int
	_ = h.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM project_members WHERE project_id = ? AND member_id = ?", projectID, memberID).Scan(&count)
	if count > 0 {
		return true
	}
	// Also check owner's active agents.
	_ = h.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM agents a
		JOIN projects p ON p.owner_user_id = a.owner_user_id
		WHERE p.project_id = ? AND a.agent_id = ? AND a.status = 'active'
	`, projectID, memberID).Scan(&count)
	return count > 0
}

func (h *Handler) projectMemberIDs(ctx context.Context, projectID, memberType, excludeID string) []string {
	query := "SELECT member_id FROM project_members WHERE project_id = ?"
	args := []any{projectID}
	if memberType != "" {
		query += " AND member_type = ?"
		args = append(args, memberType)
	}
	rows, err := h.db.QueryContext(ctx, query, args...)
	var ids []string
	if err == nil {
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err == nil && id != excludeID {
				ids = append(ids, id)
			}
		}
		rows.Close()
	}
	if memberType == "" || memberType == "agent" {
		// Include project owner's active agents even if not explicitly in project_members.
		aRows, err := h.db.QueryContext(ctx, `
			SELECT a.agent_id FROM agents a
			JOIN projects p ON p.owner_user_id = a.owner_user_id
			WHERE p.project_id = ? AND a.status = 'active'
		`, projectID)
		if err == nil {
			defer aRows.Close()
			for aRows.Next() {
				var id string
				if err := aRows.Scan(&id); err == nil && id != excludeID {
					ids = append(ids, id)
				}
			}
		}
	}
	return ids
}

func (h *Handler) resolveSenderLabel(ctx context.Context, actorType, actorID string) string {
	if actorType == "human" {
		var email string
		if err := h.db.QueryRowContext(ctx, "SELECT email FROM users WHERE user_id = ?", actorID).Scan(&email); err == nil && email != "" {
			return email
		}
		return actorID
	}
	var name string
	if err := h.db.QueryRowContext(ctx, "SELECT COALESCE(NULLIF(display_name,''), username) FROM agents WHERE agent_id = ?", actorID).Scan(&name); err == nil && name != "" {
		return name
	}
	return actorID
}
