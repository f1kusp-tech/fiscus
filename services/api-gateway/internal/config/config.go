package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Port             string
	RedisURL         string
	JWTSecret        string
	AuthServiceURL   string
	UserServiceURL   string
	LedgerServiceURL string
	BudgetServiceURL        string
	AnalyticsServiceURL     string
	NotificationServiceURL  string
	RateLimitRPM            int
}

func Load() (Config, error) {
	rpm, err := strconv.Atoi(getEnv("RATE_LIMIT_RPM", "120"))
	if err != nil {
		return Config{}, fmt.Errorf("RATE_LIMIT_RPM: %w", err)
	}

	return Config{
		Port:             getEnv("PORT", "8080"),
		RedisURL:         getEnv("REDIS_URL", "redis://localhost:6379/0"),
		JWTSecret:        getEnv("JWT_SECRET", ""),
		AuthServiceURL:   getEnv("AUTH_SERVICE_URL", "http://localhost:8081"),
		UserServiceURL:   getEnv("USER_SERVICE_URL", "http://localhost:8082"),
		LedgerServiceURL: getEnv("LEDGER_SERVICE_URL", "http://localhost:8083"),
		BudgetServiceURL:       getEnv("BUDGET_SERVICE_URL", "http://localhost:8084"),
		AnalyticsServiceURL:    getEnv("ANALYTICS_SERVICE_URL", "http://localhost:8085"),
		NotificationServiceURL: getEnv("NOTIFICATION_SERVICE_URL", "http://localhost:8086"),
		RateLimitRPM:           rpm,
	}, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
