package config

import (
	"log"
	"os"
	"time"

	"github.com/joho/godotenv"
	"github.com/pozzdol/backend-saluyu/internal/mail"
)

type Config struct {
	DBSource    string
	ServerPort  string
	JWTSecret   string
	JWTDuration time.Duration
	// RefreshDuration is how long a login lasts without activity; JWTDuration should stay short.
	RefreshDuration time.Duration
	// Mail is optional: without SMTP_PASSWORD or RESEND_API_KEY emails are printed to the log.
	Mail mail.Config
	// AppURL is the frontend origin that links in emails point to.
	AppURL string
	// AIEndpoint is an OpenAI-compatible API base URL. Optional: without AIAPIKey the assistant answers 503.
	AIEndpoint string
	AIAPIKey   string
	AIModel    string
}

func Load() *Config {
	if err := godotenv.Load(); err != nil {
		log.Printf("error load env: %v", err)
	}

	return &Config{
		DBSource:        mustEnv("DB_SOURCE"),
		ServerPort:      getEnv("SERVER_PORT", ":12152"),
		JWTSecret:       mustEnv("JWT_SECRET"),
		JWTDuration:     getDuration("JWT_DURATION", "15m"),
		RefreshDuration: getDuration("REFRESH_DURATION", "720h"),
		Mail: mail.Config{
			From:         getEnv("MAIL_FROM", "Saluyu <noreply@fikriachmad.dev>"),
			SMTPAddr:     getEnv("SMTP_ADDR", "smtp.gmail.com:587"),
			SMTPUser:     os.Getenv("SMTP_USER"),
			SMTPPassword: os.Getenv("SMTP_PASSWORD"),
			ResendAPIKey: os.Getenv("RESEND_API_KEY"),
		},
		AppURL:     getEnv("APP_URL", "http://localhost:5173"),
		AIEndpoint: getEnv("AI_ENDPOINT", "https://api.openai.com/v1"),
		AIAPIKey:   os.Getenv("AI_API_KEY"),
		AIModel:    getEnv("AI_MODEL", "gpt-4o-mini"),
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func mustEnv(key string) string {
	value := os.Getenv(key)
	if value == "" {
		log.Fatalf("%s is required", key)
	}
	return value
}

func getDuration(key, fallback string) time.Duration {
	d, err := time.ParseDuration(getEnv(key, fallback))
	if err != nil {
		log.Fatalf("invalid %s: %v", key, err)
	}
	return d
}
