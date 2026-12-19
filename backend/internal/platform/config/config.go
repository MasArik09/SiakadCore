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
	PaymentWebhookSecret      string
	PaymentProvider           string
	PayMockBaseURL            string
	PayMockSecretKey          string
	PayMockWebhookSecret      string
	PayMockDefaultChannel     string
	AppPublicURL              string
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
		PaymentWebhookSecret:      getEnv("PAYMENT_WEBHOOK_SECRET", "siakadcore-dev-webhook-hmac-secret-change-me"),
		PaymentProvider:           getEnv("PAYMENT_PROVIDER", "mock"),
		PayMockBaseURL:            getEnv("PAYMOCK_BASE_URL", "http://host.docker.internal:4050"),
		PayMockSecretKey:          getEnv("PAYMOCK_SECRET_KEY", "sk_test_demo_paymock_001"),
		PayMockWebhookSecret:      getEnv("PAYMOCK_WEBHOOK_SECRET", "whsec_demo_paymock_001"),
		PayMockDefaultChannel:     getEnv("PAYMOCK_DEFAULT_CHANNEL", "BCA_VA"),
		AppPublicURL:              getEnv("APP_PUBLIC_URL", "http://localhost:3000"),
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
