package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	Port             string
	DatabaseURL      string
	KafkaBrokers     []string
	KafkaGroupID     string
	MigrationsPath   string
	InternalSecret   string
}

func Load() (Config, error) {
	brokers := strings.Split(getEnv("KAFKA_BROKERS", "localhost:9092"), ",")

	return Config{
		Port:           getEnv("PORT", "8082"),
		DatabaseURL:    getEnv("DATABASE_URL", "postgres://fiscus:fiscus@localhost:5432/fiscus_user?sslmode=disable"),
		KafkaBrokers:   brokers,
		KafkaGroupID:   getEnv("KAFKA_GROUP_ID", "user-service-v1"),
		MigrationsPath: getEnv("MIGRATIONS_PATH", "services/user-service/migrations"),
		InternalSecret: getEnv("INTERNAL_SERVICE_SECRET", ""),
	}, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func (c Config) Validate() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	return nil
}
