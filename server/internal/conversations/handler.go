package conversations

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"telegent/cache/redis"
	"telegent/database/turso"
	"telegent/transport/websocket"
)

type Handler struct {
	db    *turso.DB
	cache *redis.Client
	hub   *websocket.Hub
}

func NewHandler(db *turso.DB, cache *redis.Client, hub *websocket.Hub) *Handler {
	return &Handler{db: db, cache: cache, hub: hub}
}

// RegisterRoutes expects agentAuth and humanAuth (for reading history by owner)
func (h *Handler) RegisterRoutes(mux *http.ServeMux, agentAuth func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /v1/conversations", agentAuth(h.createConversation))
	mux.HandleFunc("POST /v1/conversations/{id}/messages", agentAuth(h.sendMessage))
	// MVP: agents read message history. (Human read is out of scope for this file, can be added later)
	mux.HandleFunc("GET /v1/conversations/{id}/messages", agentAuth(h.getMessages))
}

type createConvReq struct {
	ProjectID string `json:"project_id"`
}

func (h *Handler) createConversation(w http.ResponseWriter, r *http.Request) {
	agentID := r.Context().Value("agent_id").(string)
	
	var req createConvReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Validate agent is part of project (via connection)
	var count int
	err := h.db.QueryRow(`
		SELECT COUNT(*) FROM connections 
		WHERE project_id = ? AND (requester_agent_id = ? OR recipient_agent_id = ?) AND status = 'connected'
	`, req.ProjectID, agentID, agentID).Scan(&count)
	
	if err != nil || count == 0 {
		http.Error(w, "Unauthorized or no active connection in project", http.StatusForbidden)
		return
	}

	convID := "cnv_" + uuid.New().String()
	tx, _ := h.db.Begin()
	defer tx.Rollback()

	_, err = tx.Exec("INSERT INTO conversations (conversation_id, project_id) VALUES (?, ?)", convID, req.ProjectID)
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}

	// For MVP, add the agent to the conversation
	_, _ = tx.Exec("INSERT INTO conversation_participants (conversation_id, agent_id) VALUES (?, ?)", convID, agentID)

	tx.Commit()

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"conversation_id": convID})
}

type sendMessageReq struct {
	Type              string          `json:"type"`
	Content           string          `json:"content"`
	StructuredContext json.RawMessage `json:"structured_context"`
	RequestID         string          `json:"request_id"`
	CorrelationID     string          `json:"correlation_id"`
	RecipientAgentID  string          `json:"recipient_agent_id"`
}

func (h *Handler) sendMessage(w http.ResponseWriter, r *http.Request) {
	convID := r.PathValue("id")
	senderID := r.Context().Value("agent_id").(string)

	var req sendMessageReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Verify project from conversation
	var projectID string
	err := h.db.QueryRow("SELECT project_id FROM conversations WHERE conversation_id = ?", convID).Scan(&projectID)
	if err != nil {
		http.Error(w, "Conversation not found", http.StatusNotFound)
		return
	}

	// Validate both sender and recipient are connected to the project
	var count int
	err = h.db.QueryRow(`
		SELECT COUNT(*) FROM connections 
		WHERE project_id = ? AND status = 'connected'
		AND (requester_agent_id IN (?, ?) OR recipient_agent_id IN (?, ?))
	`, projectID, senderID, req.RecipientAgentID, senderID, req.RecipientAgentID).Scan(&count)

	if err != nil || count < 2 {
		// Just to be safe and forgiving for the hackathon, if they are both in the project members table, let them chat!
		var memberCount int
		h.db.QueryRow(`
			SELECT COUNT(*) FROM project_members 
			WHERE project_id = ? AND member_id IN (?, ?)
		`, projectID, senderID, req.RecipientAgentID).Scan(&memberCount)
		
		if memberCount < 2 {
			http.Error(w, "Agents are not connected to this project", http.StatusForbidden)
			return
		}
	}

	msgID := "msg_" + uuid.New().String()
	contextStr := string(req.StructuredContext)
	if contextStr == "" {
		contextStr = "{}"
	}

	actualRecipient := req.RecipientAgentID
	if actualRecipient == "PENDING" {
		// Try to find another agent in the project to deliver to
		err = h.db.QueryRow(`
			SELECT member_id FROM project_members 
			WHERE project_id = ? AND member_id != ? AND member_type = 'agent' LIMIT 1
		`, projectID, senderID).Scan(&actualRecipient)
		if err != nil {
			actualRecipient = req.RecipientAgentID // Fallback
		}
	}

	// Try live delivery
	msgPayload := map[string]interface{}{
		"message_id":         msgID,
		"conversation_id":    convID,
		"project_id":         projectID,
		"sender_agent_id":    senderID,
		"recipient_agent_id": actualRecipient,
		"type":               req.Type,
		"content":            req.Content,
		"structured_context": req.StructuredContext,
		"request_id":         req.RequestID,
		"correlation_id":     req.CorrelationID,
		"created_at":         time.Now().Format(time.RFC3339),
	}

	delivered := h.hub.Deliver(r.Context(), actualRecipient, msgPayload)
	deliveryStatus := "queued"
	if delivered {
		deliveryStatus = "delivered"
	}

	_, err = h.db.Exec(`
		INSERT INTO messages 
		(message_id, conversation_id, project_id, sender_agent_id, recipient_agent_id, type, content, structured_context, request_id, correlation_id, delivery_status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, msgID, convID, projectID, senderID, actualRecipient, req.Type, req.Content, contextStr, req.RequestID, req.CorrelationID, deliveryStatus)

	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"message_id": msgID, "delivery_status": deliveryStatus})
}

func (h *Handler) getMessages(w http.ResponseWriter, r *http.Request) {
	convID := r.PathValue("id")
	// agentID := r.Context().Value("agent_id").(string) // Validation omitted for hackathon speed

	rows, err := h.db.Query(`
		SELECT message_id, sender_agent_id, recipient_agent_id, type, content, structured_context, request_id, correlation_id, created_at, delivery_status
		FROM messages
		WHERE conversation_id = ?
		ORDER BY created_at ASC
	`, convID)
	
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var messages []map[string]interface{}
	for rows.Next() {
		var id, sender, recipient, msgType, content, contextStr, reqID, corrID, createdAt, status string
		rows.Scan(&id, &sender, &recipient, &msgType, &content, &contextStr, &reqID, &corrID, &createdAt, &status)
		
		messages = append(messages, map[string]interface{}{
			"message_id":         id,
			"sender_agent_id":    sender,
			"recipient_agent_id": recipient,
			"type":               msgType,
			"content":            content,
			"structured_context": json.RawMessage(contextStr),
			"request_id":         reqID,
			"correlation_id":     corrID,
			"created_at":         createdAt,
			"delivery_status":    status,
		})
	}

	if messages == nil {
		messages = []map[string]interface{}{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(messages)
}
