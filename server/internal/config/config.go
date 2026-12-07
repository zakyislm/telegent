package config

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds all runtime configuration for the Telegent server.
// When TURSO_URL or UPSTASH_REDIS_URL/REDIS_URL are omitted, the server
// automatically falls back to local SQLite and an in-memory TTL cache so
// self-hosted and local development setups work with zero external accounts.
type Config struct {
	Port           string
	BaseURL        string
	FrontendURL    string
	AllowedOrigins []string
	DevMode        bool

	// Database (Turso libSQL or local SQLite)
	TursoURL       string
	TursoAuthToken string
	SQLitePath     string
	AutoMigrate    bool

	// Cache (Upstash/Redis or in-memory fallback)
	RedisURL   string
	RedisToken string

	// Auth & Email
	SessionSecret string
	ResendAPIKey  string
	ResendFrom    string

	// Optional Google OAuth
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string

	// Governance
	AutoApproveConnections bool
}

// Load reads configuration from .env (if present) and environment variables.
func Load() (*Config, error) {
	_ = godotenv.Load()

	port := getEnv("PORT", "8080")
	baseURL := getEnv("BASE_URL", "http://localhost:"+port)
	frontendURL := getEnv("FRONTEND_URL", "http://localhost:3000")

	originsRaw := getEnv("ALLOWED_ORIGINS", frontendURL+",http://localhost:3000,http://127.0.0.1:3000")
	var origins []string
	for _, o := range strings.Split(originsRaw, ",") {
		if trimmed := strings.TrimSpace(o); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}

	redisURL := os.Getenv("UPSTASH_REDIS_URL")
	if redisURL == "" {
		redisURL = os.Getenv("REDIS_URL")
	}
	redisToken := os.Getenv("UPSTASH_REDIS_TOKEN")
	if redisToken == "" {
		redisToken = os.Getenv("REDIS_PASSWORD")
	}

	sessionSecret := os.Getenv("SESSION_SECRET")
	if sessionSecret == "" {
		buf := make([]byte, 32)
		_, _ = rand.Read(buf)
		sessionSecret = hex.EncodeToString(buf)
		log.Println("WARN: SESSION_SECRET not set; generated ephemeral secret for this process")
	}

	googleRedirect := os.Getenv("GOOGLE_REDIRECT_URL")
	if googleRedirect == "" {
		googleRedirect = strings.TrimRight(baseURL, "/") + "/v1/auth/google/callback"
	}

	return &Config{
		Port:                   port,
		BaseURL:                strings.TrimRight(baseURL, "/"),
		FrontendURL:            strings.TrimRight(frontendURL, "/"),
		AllowedOrigins:         origins,
		DevMode:                getEnvBool("DEV_MODE", os.Getenv("TURSO_URL") == ""),
		TursoURL:               os.Getenv("TURSO_URL"),
		TursoAuthToken:         os.Getenv("TURSO_AUTH_TOKEN"),
		SQLitePath:             getEnv("SQLITE_PATH", "./data/telegent.db"),
		AutoMigrate:            getEnvBool("AUTO_MIGRATE", true),
		RedisURL:               redisURL,
		RedisToken:             redisToken,
		SessionSecret:          sessionSecret,
		ResendAPIKey:           os.Getenv("RESEND_API_KEY"),
		ResendFrom:             getEnv("RESEND_FROM", "Telegent <no-reply@telegent.dev>"),
		GoogleClientID:         os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret:     os.Getenv("GOOGLE_CLIENT_SECRET"),
		GoogleRedirectURL:      googleRedirect,
		AutoApproveConnections: getEnvBool("AUTO_APPROVE_CONNECTIONS", false),
	}, nil
}

// GoogleOAuthEnabled returns true when Google OAuth credentials are configured.
func (c *Config) GoogleOAuthEnabled() bool {
	return c.GoogleClientID != "" && c.GoogleClientSecret != ""
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
