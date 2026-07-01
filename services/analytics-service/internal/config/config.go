package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port           string
	DatabaseURL    string
	RedisURL       string
	KafkaBrokers   []string
	KafkaGroupID   string
	MigrationsPath string
	CacheTTL       time.Duration
}

func Load() Config {
	brokers := strings.Split(getEnv("KAFKA_BROKERS", "localhost:9092"), ",")
	ttlSec, _ := strconv.Atoi(getEnv("CACHE_TTL_SECONDS", "60"))

	return Config{
		Port:           getEnv("PORT", "8085"),
		DatabaseURL:    getEnv("DATABASE_URL", "postgres://fiscus:fiscus@localhost:5432/fiscus_analytics?sslmode=disable"),
		RedisURL:       getEnv("REDIS_URL", "redis://localhost:6379/0"),
		KafkaBrokers:   brokers,
		KafkaGroupID:   getEnv("KAFKA_GROUP_ID", "analytics-service-v1"),
		MigrationsPath: getEnv("MIGRATIONS_PATH", "services/analytics-service/migrations"),
		CacheTTL:       time.Duration(ttlSec) * time.Second,
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
