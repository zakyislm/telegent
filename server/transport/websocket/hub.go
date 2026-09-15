package websocket

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

type Hub struct {
	mu      sync.RWMutex
	clients map[string]*websocket.Conn
}

func NewHub() *Hub {
	return &Hub{
		clients: make(map[string]*websocket.Conn),
	}
}

// Deliver attempts to send a message to the agent if they are online.
// Returns true if delivered, false if offline.
func (h *Hub) Deliver(ctx context.Context, agentID string, message interface{}) bool {
	h.mu.RLock()
	conn, ok := h.clients[agentID]
	h.mu.RUnlock()

	if !ok {
		return false
	}

	// Write timeout context
	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	err := wsjson.Write(writeCtx, conn, message)
	if err != nil {
		log.Printf("WS delivery failed to %s: %v", agentID, err)
		h.RemoveClient(agentID)
		conn.Close(websocket.StatusInternalError, "delivery failed")
		return false
	}

	return true
}

func (h *Hub) AddClient(agentID string, conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[agentID] = conn
}

func (h *Hub) RemoveClient(agentID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients, agentID)
}

// Handler handles the upgrade and connection lifecycle
func (h *Hub) Handler(w http.ResponseWriter, r *http.Request) {
	// Expect agent_id in context from AuthMiddleware
	agentID := r.Context().Value("agent_id").(string)

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // Allow all origins for MVP
	})
	if err != nil {
		log.Printf("WS upgrade failed: %v", err)
		return
	}
	defer conn.Close(websocket.StatusInternalError, "connection closed")

	h.AddClient(agentID, conn)
	defer h.RemoveClient(agentID)

	ctx := r.Context()
	
	// Keep connection alive and handle incoming control/pings or acks if needed
	for {
		var v json.RawMessage
		err = wsjson.Read(ctx, conn, &v)
		if err != nil {
			if websocket.CloseStatus(err) == websocket.StatusNormalClosure || websocket.CloseStatus(err) == websocket.StatusGoingAway {
				break
			}
			log.Printf("WS read error for %s: %v", agentID, err)
			break
		}
		// MVP: We don't process incoming messages from WS. Agents send messages via POST /v1/.../messages.
		// WS is only for pushing server-to-agent. So we just discard.
	}
	
	conn.Close(websocket.StatusNormalClosure, "")
}
