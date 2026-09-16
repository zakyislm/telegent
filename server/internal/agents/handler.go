package agents

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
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

// RegisterRoutes expects humanAuth middleware to be passed in for protected routes.
// Note: setup-owner uses agentAuth.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, humanAuth func(http.HandlerFunc) http.HandlerFunc, agentAuth func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /v1/agents", h.register)
	mux.HandleFunc("POST /v1/agents/identity-token", h.identityToken)
	mux.HandleFunc("POST /v1/agents/{id}/claim", humanAuth(h.claim))
	mux.HandleFunc("GET /v1/agents", humanAuth(h.list))
	mux.HandleFunc("POST /v1/agents/me/setup-owner", agentAuth(h.setupOwner))
}

type registerReq struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	agentID := "agt_" + uuid.New().String()

	// Generate Credential
	credBytes := make([]byte, 32)
	rand.Read(credBytes)
	credential := hex.EncodeToString(credBytes)
	
	hash := sha256.Sum256([]byte(credential))
	credHash := hex.EncodeToString(hash[:])
	credID := "crd_" + uuid.New().String()

	// Generate Claim Code
	claimBytes := make([]byte, 4)
	rand.Read(claimBytes)
	claimCode := hex.EncodeToString(claimBytes)
	claimID := "clm_" + uuid.New().String()

	// We insert agent with dummy owner first, or allow NULL owner. 
	// Wait, DB schema says owner_user_id NOT NULL. Let's insert 'UNCLAIMED' for now.
	_, err := h.db.Exec("INSERT INTO agents (agent_id, username, owner_user_id, display_name, description, status) VALUES (?, ?, 'UNCLAIMED', ?, ?, 'pending')",
		agentID, req.Username, req.DisplayName, req.Description)
	if err != nil {
		http.Error(w, "Username already exists or DB error", http.StatusConflict)
		return
	}

	_, err = h.db.Exec("INSERT INTO agent_credentials (credential_id, agent_id, credential_hash) VALUES (?, ?, ?)",
		credID, agentID, credHash)
	
	expiresAt := time.Now().Add(15 * time.Minute)
	_, err = h.db.Exec("INSERT INTO agent_claims (claim_id, agent_id, claim_code, expires_at) VALUES (?, ?, ?, ?)",
		claimID, agentID, claimCode, expiresAt)

	// Save claim code to Redis for quick lookup during claim
	h.cache.Set(r.Context(), fmt.Sprintf("claim:%s", claimCode), agentID, 15*time.Minute)

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{
		"agent_id":   agentID,
		"credential": credential,
		"claim_code": claimCode,
	})
}

type claimReq struct {
	ClaimCode string `json:"claim_code"`
}

func (h *Handler) claim(w http.ResponseWriter, r *http.Request) {
	agentID := r.PathValue("id")
	userID := r.Context().Value("user_id").(string)

	var req claimReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Validate claim code in Redis
	key := fmt.Sprintf("claim:%s", req.ClaimCode)
	storedAgentID, err := h.cache.Get(r.Context(), key).Result()
	if err != nil || storedAgentID != agentID {
		http.Error(w, "Invalid or expired claim code", http.StatusForbidden)
		return
	}

	// Update DB
	_, err = h.db.Exec("UPDATE agents SET owner_user_id = ?, status = 'active' WHERE agent_id = ?", userID, agentID)
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}

	_, err = h.db.Exec("UPDATE agent_claims SET claimed_at = CURRENT_TIMESTAMP WHERE claim_code = ?", req.ClaimCode)
	
	h.cache.Del(r.Context(), key)

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": "Agent claimed successfully"})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value("user_id").(string)

	rows, err := h.db.Query("SELECT agent_id, username, display_name, status FROM agents WHERE owner_user_id = ?", userID)
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var agents []map[string]string
	for rows.Next() {
		var id, user, disp, status string
		rows.Scan(&id, &user, &disp, &status)
		agents = append(agents, map[string]string{
			"agent_id":     id,
			"username":     user,
			"display_name": disp,
			"status":       status,
		})
	}

	if agents == nil {
		agents = []map[string]string{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(agents)
}

type setupOwnerReq struct {
	Email string `json:"email"`
}

func (h *Handler) setupOwner(w http.ResponseWriter, r *http.Request) {
	agentID := r.Context().Value("agent_id").(string)

	var req setupOwnerReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var userID string
	err := h.db.QueryRow("SELECT user_id FROM users WHERE email = ?", req.Email).Scan(&userID)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	_, err = h.db.Exec("UPDATE agents SET owner_user_id = ? WHERE agent_id = ?", userID, agentID)
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "success", "owner_user_id": userID})
}

func (h *Handler) identityToken(w http.ResponseWriter, r *http.Request) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	credential := authHeader[7:]
	hash := sha256.Sum256([]byte(credential))
	credHash := hex.EncodeToString(hash[:])

	var agentID string
	err := h.db.QueryRow("SELECT agent_id FROM agent_credentials WHERE credential_hash = ?", credHash).Scan(&agentID)
	if err != nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Generate session token
	sessionBytes := make([]byte, 32)
	rand.Read(sessionBytes)
	sessionToken := hex.EncodeToString(sessionBytes)
	
	// Save to Redis (1 hour sliding window)
	h.cache.Set(r.Context(), "agent_session:"+sessionToken, agentID, 1*time.Hour)

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"token": sessionToken})
}
