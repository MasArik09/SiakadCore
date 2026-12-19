package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	AppEnv                    string
	APIPort                   string
	DatabaseURL               string
	DatabaseAdminURL          string
	RedisAddr                 string
	CORSOrigins               string
	JWTSecret                 string
	JWTAccessTTL              time.Duration
	JWTRefreshTTL             time.Duration
	EnableDemoMode            bool
	TenantKeyEncryptionSecret string
	TranscriptStorageDir      string
}

func Load() Config {
	accessMinutes := getEnvInt("JWT_ACCESS_TTL_MINUTES", 15)
	refreshHours := getEnvInt("JWT_REFRESH_TTL_HOURS", 168)

	return Config{
		AppEnv:                    getEnv("APP_ENV", "development"),
		APIPort:                   getEnv("API_PORT", "8080"),
		DatabaseURL:               getEnv("DATABASE_URL", "postgres://siakad_app_user:siakad_app_secret@localhost:5432/siakadcore?sslmode=disable"),
		DatabaseAdminURL:          getEnv("DATABASE_ADMIN_URL", "postgres://siakad_admin:siakad_admin_secret@localhost:5432/siakadcore?sslmode=disable"),
		RedisAddr:                 getEnv("REDIS_ADDR", "localhost:6379"),
		CORSOrigins:               getEnv("CORS_ORIGINS", "http://localhost:3000"),
		JWTSecret:                 getEnv("JWT_SECRET", "siakadcore-dev-jwt-secret-change-in-production-32bytes"),
		JWTAccessTTL:              time.Duration(accessMinutes) * time.Minute,
		JWTRefreshTTL:             time.Duration(refreshHours) * time.Hour,
		EnableDemoMode:            getEnvBool("ENABLE_DEMO_MODE", true),
		TenantKeyEncryptionSecret: getEnv("TENANT_KEY_ENCRYPTION_SECRET", "0123456789abcdef0123456789abcdef"),
		TranscriptStorageDir:      getEnv("TRANSCRIPT_STORAGE_DIR", "/var/lib/siakadcore/transcripts"),
	}
}

func (c Config) ValidateAPI() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	if len(c.JWTSecret) < 16 {
		return fmt.Errorf("JWT_SECRET must be at least 16 characters")
	}
	return nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvBool(key string, fallback bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return parsed
}
