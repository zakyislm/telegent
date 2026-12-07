package auth

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"telegent/internal/audit"
	"telegent/internal/common"
	"telegent/internal/config"
	"telegent/internal/store"
)

type Handler struct {
	db    *store.DB
	cache store.Cache
	cfg   *config.Config
	audit *audit.Recorder
}

func NewHandler(db *store.DB, cache store.Cache, cfg *config.Config, auditor *audit.Recorder) *Handler {
	return &Handler{db: db, cache: cache, cfg: cfg, audit: auditor}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/auth/providers", h.providers)
	mux.HandleFunc("POST /v1/auth/register", h.register)
	mux.HandleFunc("POST /v1/auth/resend-otp", h.resendOTP)
	mux.HandleFunc("POST /v1/auth/verify-otp", h.verifyOTP)
	mux.HandleFunc("POST /v1/auth/login", h.login)
	mux.HandleFunc("POST /v1/auth/logout", h.logout)
	mux.HandleFunc("GET /v1/auth/me", h.AuthMiddleware(h.me))
	mux.HandleFunc("GET /v1/auth/google/login", h.googleLogin)
	mux.HandleFunc("GET /v1/auth/google/callback", h.googleCallback)
}

func (h *Handler) providers(w http.ResponseWriter, _ *http.Request) {
	common.WriteJSON(w, http.StatusOK, map[string]any{
		"email_password": true,
		"google":         h.cfg.GoogleOAuthEnabled(),
		"dev_mode":       h.cfg.DevMode,
	})
}

type registerReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := common.DecodeJSON(w, r, &req); err != nil {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if !strings.Contains(req.Email, "@") || len(req.Email) < 5 {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_email", "A valid email address is required")
		return
	}
	if len(req.Password) < 8 {
		common.WriteError(w, r, http.StatusBadRequest, "weak_password", "Password must be at least 8 characters")
		return
	}

	if err := h.checkOTPRateLimit(r.Context(), req.Email); err != nil {
		common.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", err.Error())
		return
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "hash_error", "Failed to process password")
		return
	}

	userID := "usr_" + uuid.NewString()
	_, err = h.db.ExecContext(r.Context(),
		"INSERT INTO users (user_id, email, password_hash, email_verified) VALUES (?, ?, ?, FALSE)",
		userID, req.Email, string(hashed),
	)
	if err != nil {
		common.WriteError(w, r, http.StatusConflict, "email_exists", "An account with this email already exists")
		return
	}

	otp, err := h.issueOTP(r.Context(), userID, req.Email)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "otp_error", "Failed to issue verification code")
		return
	}

	h.audit.Record(r.Context(), "human", userID, "user.registered", "user", userID, "", map[string]string{"email": req.Email})

	resp := map[string]any{
		"user_id": userID,
		"message": "Verification OTP sent to email",
	}
	if h.cfg.DevMode && h.cfg.ResendAPIKey == "" {
		resp["dev_otp"] = otp
	}
	common.WriteJSON(w, http.StatusCreated, resp)
}

type resendOTPReq struct {
	Email string `json:"email"`
}

func (h *Handler) resendOTP(w http.ResponseWriter, r *http.Request) {
	var req resendOTPReq
	if err := common.DecodeJSON(w, r, &req); err != nil {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if err := h.checkOTPRateLimit(r.Context(), req.Email); err != nil {
		common.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", err.Error())
		return
	}

	var userID string
	var verified bool
	err := h.db.QueryRowContext(r.Context(), "SELECT user_id, email_verified FROM users WHERE email = ?", req.Email).Scan(&userID, &verified)
	if err != nil {
		// Return generic success to prevent email enumeration.
		common.WriteJSON(w, http.StatusOK, map[string]string{"message": "If an unverified account exists, a new OTP was sent"})
		return
	}
	if verified {
		common.WriteJSON(w, http.StatusOK, map[string]string{"message": "Account is already verified"})
		return
	}

	otp, err := h.issueOTP(r.Context(), userID, req.Email)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "otp_error", "Failed to issue verification code")
		return
	}

	resp := map[string]any{"user_id": userID, "message": "New OTP sent"}
	if h.cfg.DevMode && h.cfg.ResendAPIKey == "" {
		resp["dev_otp"] = otp
	}
	common.WriteJSON(w, http.StatusOK, resp)
}

type verifyReq struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	OTP    string `json:"otp"`
}

func (h *Handler) verifyOTP(w http.ResponseWriter, r *http.Request) {
	var req verifyReq
	if err := common.DecodeJSON(w, r, &req); err != nil {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}

	userID := strings.TrimSpace(req.UserID)
	if userID == "" && req.Email != "" {
		_ = h.db.QueryRowContext(r.Context(), "SELECT user_id FROM users WHERE email = ?", strings.ToLower(strings.TrimSpace(req.Email))).Scan(&userID)
	}
	if userID == "" || strings.TrimSpace(req.OTP) == "" {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_request", "user_id (or email) and otp are required")
		return
	}

	key := fmt.Sprintf("otp:%s:register", userID)
	storedHash, err := h.cache.Get(r.Context(), key)
	if err != nil || storedHash != common.SHA256Hex(strings.TrimSpace(req.OTP)) {
		common.WriteError(w, r, http.StatusUnauthorized, "invalid_otp", "Invalid or expired OTP")
		return
	}

	if _, err := h.db.ExecContext(r.Context(), "UPDATE users SET email_verified = TRUE, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?", userID); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to verify user")
		return
	}
	_ = h.cache.Del(r.Context(), key)

	h.audit.Record(r.Context(), "human", userID, "user.verified", "user", userID, "", nil)
	common.WriteJSON(w, http.StatusOK, map[string]string{"message": "Email verified"})
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := common.DecodeJSON(w, r, &req); err != nil {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_json", "Invalid request body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	var userID, hash sql.NullString
	var verified bool
	err := h.db.QueryRowContext(r.Context(),
		"SELECT user_id, password_hash, email_verified FROM users WHERE email = ?",
		req.Email,
	).Scan(&userID, &hash, &verified)
	if errors.Is(err, sql.ErrNoRows) || !hash.Valid {
		common.WriteError(w, r, http.StatusUnauthorized, "invalid_credentials", "Invalid email or password")
		return
	} else if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Database error")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hash.String), []byte(req.Password)); err != nil {
		common.WriteError(w, r, http.StatusUnauthorized, "invalid_credentials", "Invalid email or password")
		return
	}
	if !verified {
		common.WriteError(w, r, http.StatusForbidden, "email_unverified", "Please verify your email address before signing in")
		return
	}

	token, err := h.createSession(r.Context(), userID.String)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "session_error", "Failed to create session")
		return
	}

	h.audit.Record(r.Context(), "human", userID.String, "user.logged_in", "user", userID.String, "", map[string]string{"method": "password"})
	common.WriteJSON(w, http.StatusOK, map[string]string{
		"token":   token,
		"user_id": userID.String,
		"email":   req.Email,
	})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	token := common.ExtractBearerToken(r, false)
	if token != "" {
		_ = h.cache.Del(r.Context(), "session:"+token)
	}
	common.WriteJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	userID, ok := common.UserIDFromContext(r.Context())
	if !ok {
		common.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}

	var email string
	var verified bool
	err := h.db.QueryRowContext(r.Context(), "SELECT email, email_verified FROM users WHERE user_id = ?", userID).Scan(&email, &verified)
	if err != nil {
		common.WriteError(w, r, http.StatusNotFound, "not_found", "User not found")
		return
	}

	common.WriteJSON(w, http.StatusOK, map[string]any{
		"user_id":        userID,
		"email":          email,
		"email_verified": verified,
	})
}

func (h *Handler) googleLogin(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.GoogleOAuthEnabled() {
		common.WriteError(w, r, http.StatusNotImplemented, "oauth_disabled", "Google OAuth is not configured on this server")
		return
	}

	state, err := common.RandomHex(16)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "oauth_error", "Failed to initialize OAuth state")
		return
	}
	if err := h.cache.Set(r.Context(), "oauth_state:"+state, "1", 5*time.Minute); err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "cache_error", "Failed to store OAuth state")
		return
	}

	params := url.Values{
		"client_id":     {h.cfg.GoogleClientID},
		"redirect_uri":  {h.cfg.GoogleRedirectURL},
		"response_type": {"code"},
		"scope":         {"openid email profile"},
		"state":         {state},
		"access_type":   {"online"},
		"prompt":        {"select_account"},
	}
	http.Redirect(w, r, "https://accounts.google.com/o/oauth2/v2/auth?"+params.Encode(), http.StatusTemporaryRedirect)
}

func (h *Handler) googleCallback(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.GoogleOAuthEnabled() {
		common.WriteError(w, r, http.StatusNotImplemented, "oauth_disabled", "Google OAuth is not configured")
		return
	}

	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	if state == "" || code == "" {
		common.WriteError(w, r, http.StatusBadRequest, "invalid_oauth", "Missing state or code")
		return
	}
	if _, err := h.cache.Get(r.Context(), "oauth_state:"+state); err != nil {
		common.WriteError(w, r, http.StatusUnauthorized, "invalid_state", "Invalid or expired OAuth state")
		return
	}
	_ = h.cache.Del(r.Context(), "oauth_state:"+state)

	// Exchange authorization code for access token.
	form := url.Values{
		"code":          {code},
		"client_id":     {h.cfg.GoogleClientID},
		"client_secret": {h.cfg.GoogleClientSecret},
		"redirect_uri":  {h.cfg.GoogleRedirectURL},
		"grant_type":    {"authorization_code"},
	}
	tokenResp, err := http.PostForm("https://oauth2.googleapis.com/token", form)
	if err != nil || tokenResp.StatusCode != http.StatusOK {
		common.WriteError(w, r, http.StatusBadGateway, "oauth_exchange_failed", "Failed to exchange Google OAuth code")
		return
	}
	defer tokenResp.Body.Close()

	var tokData struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(tokenResp.Body).Decode(&tokData); err != nil || tokData.AccessToken == "" {
		common.WriteError(w, r, http.StatusBadGateway, "oauth_token_invalid", "Invalid Google token response")
		return
	}

	// Fetch Google user profile.
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, "https://www.googleapis.com/oauth2/v2/userinfo", nil)
	req.Header.Set("Authorization", "Bearer "+tokData.AccessToken)
	userResp, err := http.DefaultClient.Do(req)
	if err != nil || userResp.StatusCode != http.StatusOK {
		common.WriteError(w, r, http.StatusBadGateway, "oauth_profile_failed", "Failed to fetch Google user profile")
		return
	}
	defer userResp.Body.Close()

	var profile struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(userResp.Body).Decode(&profile); err != nil || profile.Email == "" {
		common.WriteError(w, r, http.StatusBadGateway, "oauth_profile_invalid", "Google profile missing email")
		return
	}
	profile.Email = strings.ToLower(strings.TrimSpace(profile.Email))

	var userID string
	err = h.db.QueryRowContext(r.Context(), "SELECT user_id FROM users WHERE google_subject = ? OR email = ?", profile.ID, profile.Email).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		userID = "usr_" + uuid.NewString()
		_, err = h.db.ExecContext(r.Context(),
			"INSERT INTO users (user_id, email, email_verified, google_subject) VALUES (?, ?, TRUE, ?)",
			userID, profile.Email, profile.ID,
		)
		if err != nil {
			common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Failed to create OAuth user")
			return
		}
	} else if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "db_error", "Database error")
		return
	} else {
		_, _ = h.db.ExecContext(r.Context(),
			"UPDATE users SET google_subject = COALESCE(google_subject, ?), email_verified = TRUE, updated_at = CURRENT_TIMESTAMP WHERE user_id = ?",
			profile.ID, userID,
		)
	}

	token, err := h.createSession(r.Context(), userID)
	if err != nil {
		common.WriteError(w, r, http.StatusInternalServerError, "session_error", "Failed to create session")
		return
	}

	h.audit.Record(r.Context(), "human", userID, "user.logged_in", "user", userID, "", map[string]string{"method": "google"})
	redirectTarget := fmt.Sprintf("%s/auth/success?token=%s", h.cfg.FrontendURL, url.QueryEscape(token))
	http.Redirect(w, r, redirectTarget, http.StatusTemporaryRedirect)
}

func (h *Handler) createSession(ctx context.Context, userID string) (string, error) {
	token, err := common.RandomHex(32)
	if err != nil {
		return "", err
	}
	if err := h.cache.Set(ctx, "session:"+token, userID, 24*time.Hour); err != nil {
		return "", err
	}
	return token, nil
}

func (h *Handler) checkOTPRateLimit(ctx context.Context, email string) error {
	key := "ratelimit:otp:" + common.SHA256Hex(email)
	n, err := h.cache.IncrWithTTL(ctx, key, 10*time.Minute)
	if err != nil {
		return nil // fail-open only on cache error
	}
	if n > 5 {
		return errors.New("too many OTP requests; please wait a few minutes")
	}
	return nil
}

func (h *Handler) issueOTP(ctx context.Context, userID, email string) (string, error) {
	otp, err := common.RandomDigits(6)
	if err != nil {
		return "", err
	}
	key := fmt.Sprintf("otp:%s:register", userID)
	if err := h.cache.Set(ctx, key, common.SHA256Hex(otp), 10*time.Minute); err != nil {
		return "", err
	}

	if h.cfg.ResendAPIKey != "" {
		if err := h.sendResendEmail(ctx, email, otp); err != nil {
			log.Printf("WARN: failed to send OTP via Resend to %s: %v", email, err)
			return "", err
		}
	} else {
		log.Printf("[DEV OTP] email=%s user_id=%s otp=%s", email, userID, otp)
	}
	return otp, nil
}

func (h *Handler) sendResendEmail(ctx context.Context, to, otp string) error {
	payload := map[string]any{
		"from":    h.cfg.ResendFrom,
		"to":      []string{to},
		"subject": "Your Telegent verification code",
		"text":    fmt.Sprintf("Your Telegent verification code is: %s\n\nThis code expires in 10 minutes.", otp),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+h.cfg.ResendAPIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("resend status %d: %s", resp.StatusCode, string(raw))
	}
	return nil
}
