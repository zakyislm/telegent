package auth

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"telegent/cache/redis"
	"telegent/config"
	"telegent/database/turso"
)

type Handler struct {
	db    *turso.DB
	cache *redis.Client
	cfg   *config.Config
}

func NewHandler(db *turso.DB, cache *redis.Client, cfg *config.Config) *Handler {
	return &Handler{db: db, cache: cache, cfg: cfg}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/auth/register", h.register)
	mux.HandleFunc("POST /v1/auth/verify-otp", h.verifyOTP)
	mux.HandleFunc("POST /v1/auth/login", h.login)
	mux.HandleFunc("POST /v1/auth/logout", h.logout)
	mux.HandleFunc("GET /v1/auth/me", h.AuthMiddleware(h.me))
}

type registerReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(req.Password), 10)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	userID := "usr_" + uuid.New().String()
	_, err = h.db.Exec("INSERT INTO users (user_id, email, password_hash) VALUES (?, ?, ?)", userID, req.Email, string(hashed))
	if err != nil {
		http.Error(w, "Email already exists or DB error", http.StatusConflict)
		return
	}

	// Generate OTP (fixed 123456 for MVP if no resend, but let's make it random)
	otp := "123456" // Hardcoded for hackathon speed testing, replace with random later
	key := fmt.Sprintf("otp:%s:register", userID)
	h.cache.Set(r.Context(), key, otp, 5*time.Minute)

	log.Printf("MOCK EMAIL: Sent OTP %s to %s", otp, req.Email)

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"user_id": userID, "message": "OTP sent to email"})
}

type verifyReq struct {
	UserID string `json:"user_id"`
	OTP    string `json:"otp"`
}

func (h *Handler) verifyOTP(w http.ResponseWriter, r *http.Request) {
	var req verifyReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	key := fmt.Sprintf("otp:%s:register", req.UserID)
	stored, err := h.cache.Get(r.Context(), key).Result()
	if err != nil || stored != req.OTP {
		http.Error(w, "Invalid or expired OTP", http.StatusUnauthorized)
		return
	}

	_, err = h.db.Exec("UPDATE users SET email_verified = true WHERE user_id = ?", req.UserID)
	if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}

	h.cache.Del(r.Context(), key)

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message": "Email verified"})
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var userID, hash string
	var verified bool
	err := h.db.QueryRow("SELECT user_id, password_hash, email_verified FROM users WHERE email = ?", req.Email).Scan(&userID, &hash, &verified)
	if err == sql.ErrNoRows {
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	} else if err != nil {
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)); err != nil {
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	if !verified {
		http.Error(w, "Email not verified", http.StatusForbidden)
		return
	}

	// Generate session token
	tokenBytes := make([]byte, 32)
	rand.Read(tokenBytes)
	token := hex.EncodeToString(tokenBytes)

	// Store in Redis
	key := fmt.Sprintf("session:%s", token)
	h.cache.Set(r.Context(), key, userID, 24*time.Hour)

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"token": token, "user_id": userID})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("Authorization")
	if len(token) > 7 && token[:7] == "Bearer " {
		token = token[7:]
		h.cache.Del(r.Context(), fmt.Sprintf("session:%s", token))
	}
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	userID := r.Context().Value("user_id").(string)

	var email string
	err := h.db.QueryRow("SELECT email FROM users WHERE user_id = ?", userID).Scan(&email)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"user_id": userID, "email": email})
}
