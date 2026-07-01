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
	MigrationsPath string
	SMTPHost       string
	SMTPPort       string
	SMTPUser       string
	SMTPPassword   string
	SMTPFrom       string
}

func Load() Config {
	brokers := strings.Split(getEnv("KAFKA_BROKERS", "localhost:9092"), ",")

	return Config{
		Port:           getEnv("PORT", "8086"),
		DatabaseURL:    getEnv("DATABASE_URL", "postgres://fiscus:fiscus@localhost:5432/fiscus_notify?sslmode=disable"),
		KafkaBrokers:   brokers,
		KafkaGroupID:   getEnv("KAFKA_GROUP_ID", "notification-service-v1"),
		MigrationsPath: getEnv("MIGRATIONS_PATH", "services/notification-service/migrations"),
		SMTPHost:       getEnv("SMTP_HOST", ""),
		SMTPPort:       getEnv("SMTP_PORT", "587"),
		SMTPUser:       getEnv("SMTP_USER", ""),
		SMTPPassword:   getEnv("SMTP_PASSWORD", ""),
		SMTPFrom:       getEnv("SMTP_FROM", "noreply@fiscus.app"),
	}
}

func (c Config) SMTPEnabled() bool {
	return c.SMTPHost != ""
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
