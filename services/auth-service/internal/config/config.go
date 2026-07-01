package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

type Config struct {
	Port               string
	DatabaseURL        string
	RedisURL           string
	KafkaBrokers       []string
	JWTSecret          string
	JWTAccessTTL       time.Duration
	JWTRefreshTTL      time.Duration
	MigrationsPath     string
	UserServiceURL     string
	LedgerServiceURL   string
	InternalSecret     string
}

func Load() (Config, error) {
	accessTTL, err := time.ParseDuration(getEnv("JWT_ACCESS_TTL", "15m"))
	if err != nil {
		return Config{}, fmt.Errorf("JWT_ACCESS_TTL: %w", err)
	}

	refreshTTL, err := time.ParseDuration(getEnv("JWT_REFRESH_TTL", "168h"))
	if err != nil {
		return Config{}, fmt.Errorf("JWT_REFRESH_TTL: %w", err)
	}

	brokers := strings.Split(getEnv("KAFKA_BROKERS", "localhost:9092"), ",")

	return Config{
		Port:           getEnv("PORT", "8081"),
		DatabaseURL:    getEnv("DATABASE_URL", "postgres://fiscus:fiscus@localhost:5432/fiscus_auth?sslmode=disable"),
		RedisURL:       getEnv("REDIS_URL", "redis://localhost:6379/0"),
		KafkaBrokers:   brokers,
		JWTSecret:      getEnv("JWT_SECRET", ""),
		JWTAccessTTL:   accessTTL,
		JWTRefreshTTL:  refreshTTL,
		MigrationsPath: getEnv("MIGRATIONS_PATH", "services/auth-service/migrations"),
		UserServiceURL: getEnv("USER_SERVICE_URL", "http://localhost:8082"),
		LedgerServiceURL: getEnv("LEDGER_SERVICE_URL", "http://localhost:8083"),
		InternalSecret: getEnv("INTERNAL_SERVICE_SECRET", ""),
	}, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
