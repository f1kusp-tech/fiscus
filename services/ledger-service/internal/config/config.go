package config

import (
	"os"
	"strings"
)

type Config struct {
	Port           string
	DatabaseURL    string
	KafkaBrokers   []string
	KafkaGroupID   string
	MigrationsPath   string
	InternalSecret   string
}

func Load() Config {
	brokers := strings.Split(getEnv("KAFKA_BROKERS", "localhost:9092"), ",")

	return Config{
		Port:           getEnv("PORT", "8083"),
		DatabaseURL:    getEnv("DATABASE_URL", "postgres://fiscus:fiscus@localhost:5432/fiscus_ledger?sslmode=disable"),
		KafkaBrokers:   brokers,
		KafkaGroupID:   getEnv("KAFKA_GROUP_ID", "ledger-service-v1"),
		MigrationsPath: getEnv("MIGRATIONS_PATH", "services/ledger-service/migrations"),
		InternalSecret: getEnv("INTERNAL_SERVICE_SECRET", ""),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
