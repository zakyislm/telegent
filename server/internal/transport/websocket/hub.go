package websocket

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"telegent/internal/common"
)

// OnConnectFunc is invoked asynchronously after an actor opens a WebSocket connection.
type OnConnectFunc func(ctx context.Context, actorType, actorID string)

// Hub tracks active push-only WebSocket connections keyed by actor ID (agent_id or user_id).
type Hub struct {
	mu             sync.RWMutex
	clients        map[string]map[*websocket.Conn]struct{}
	allowedOrigins []string
	onConnect      OnConnectFunc
}

func NewHub(allowedOrigins []string) *Hub {
	return &Hub{
		clients:        make(map[string]map[*websocket.Conn]struct{}),
		allowedOrigins: allowedOrigins,
	}
}

// SetOnConnect registers a callback triggered when an actor establishes a WebSocket session.
func (h *Hub) SetOnConnect(fn OnConnectFunc) {
	h.mu.Lock()
	h.onConnect = fn
	h.mu.Unlock()
}

// Deliver pushes a JSON payload to all active WebSocket connections for actorID.
// Uses context.Background() with a 5-second timeout so sender HTTP cancellation never aborts delivery.
func (h *Hub) Deliver(actorID string, message any) bool {
	h.mu.RLock()
	connsSet := h.clients[actorID]
	conns := make([]*websocket.Conn, 0, len(connsSet))
	for c := range connsSet {
		conns = append(conns, c)
	}
	h.mu.RUnlock()

	if len(conns) == 0 {
		return false
	}

	delivered := false
	for _, conn := range conns {
		writeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := wsjson.Write(writeCtx, conn, message)
		cancel()
		if err != nil {
			log.Printf("ws: delivery failed to %s: %v", actorID, err)
			h.removeClient(actorID, conn)
			_ = conn.Close(websocket.StatusGoingAway, "write failed")
			continue
		}
		delivered = true
	}
	return delivered
}

// Disconnect closes all active WebSocket sessions for actorID (e.g., on agent revocation).
func (h *Hub) Disconnect(actorID string) {
	h.mu.Lock()
	connsSet := h.clients[actorID]
	delete(h.clients, actorID)
	h.mu.Unlock()

	for conn := range connsSet {
		_ = conn.Close(websocket.StatusPolicyViolation, "session revoked")
	}
}

// Handler upgrades an authenticated HTTP request to a push-only WebSocket connection.
func (h *Hub) Handler(w http.ResponseWriter, r *http.Request) {
	actorType, actorID, ok := common.ActorFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "WebSocket authentication required")
		return
	}

	// Non-browser CLI/agent clients often omit Origin; browser clients are checked when allowedOrigins is set.
	acceptOpts := &websocket.AcceptOptions{
		InsecureSkipVerify: true,
	}
	if len(h.allowedOrigins) > 0 && r.Header.Get("Origin") != "" {
		acceptOpts.InsecureSkipVerify = false
		acceptOpts.OriginPatterns = h.allowedOrigins
	}

	conn, err := websocket.Accept(w, r, acceptOpts)
	if err != nil {
		log.Printf("ws: accept error for %s: %v", actorID, err)
		return
	}
	defer conn.CloseNow()

	h.addClient(actorID, conn)
	defer h.removeClient(actorID, conn)

	h.mu.RLock()
	onConnect := h.onConnect
	h.mu.RUnlock()
	if onConnect != nil {
		go onConnect(context.Background(), actorType, actorID)
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Keepalive ping loop to detect dead peers behind proxies.
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				pingCtx, pingCancel := context.WithTimeout(ctx, 5*time.Second)
				err := conn.Ping(pingCtx)
				pingCancel()
				if err != nil {
					cancel()
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()

	// Push-only socket: drain inbound frames so close frames and pings are processed cleanly.
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			break
		}
	}
}

func (h *Hub) addClient(actorID string, conn *websocket.Conn) {
	h.mu.Lock()
	if h.clients[actorID] == nil {
		h.clients[actorID] = make(map[*websocket.Conn]struct{})
	}
	h.clients[actorID][conn] = struct{}{}
	h.mu.Unlock()
}

func (h *Hub) removeClient(actorID string, conn *websocket.Conn) {
	h.mu.Lock()
	if set, ok := h.clients[actorID]; ok {
		delete(set, conn)
		if len(set) == 0 {
			delete(h.clients, actorID)
		}
	}
	h.mu.Unlock()
}
