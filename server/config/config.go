package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Port             string
	TursoURL         string
	TursoAuthToken   string
	RedisURL         string
	RedisToken       string
	ResendAPIKey     string
	SessionSecret    string
}

func Load() (*Config, error) {
	_ = godotenv.Load() // Ignore error, it's fine if .env doesn't exist in prod

	c := &Config{
		Port:           getEnv("PORT", "8080"),
		TursoURL:       os.Getenv("TURSO_URL"),
		TursoAuthToken: os.Getenv("TURSO_AUTH_TOKEN"),
		RedisURL:       os.Getenv("UPSTASH_REDIS_URL"),
		RedisToken:     os.Getenv("UPSTASH_REDIS_TOKEN"),
		ResendAPIKey:   os.Getenv("RESEND_API_KEY"),
		SessionSecret:  os.Getenv("SESSION_SECRET"),
	}

	if c.TursoURL == "" {
		return nil, fmt.Errorf("TURSO_URL is required")
	}
	if c.TursoAuthToken == "" {
		return nil, fmt.Errorf("TURSO_AUTH_TOKEN is required")
	}
	if c.RedisURL == "" {
		return nil, fmt.Errorf("UPSTASH_REDIS_URL is required")
	}
	if c.SessionSecret == "" {
		return nil, fmt.Errorf("SESSION_SECRET is required")
	}

	return c, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
