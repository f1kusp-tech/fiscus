package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fiscus/fiscus/pkg/logger"
	pkgmiddleware "github.com/fiscus/fiscus/pkg/middleware"
	pkgpostgres "github.com/fiscus/fiscus/pkg/postgres"
	pkgredis "github.com/fiscus/fiscus/pkg/redis"
	"github.com/fiscus/fiscus/services/analytics-service/internal/config"
	"github.com/fiscus/fiscus/services/analytics-service/internal/consumer"
	"github.com/fiscus/fiscus/services/analytics-service/internal/handler"
	"github.com/fiscus/fiscus/services/analytics-service/internal/migrate"
	"github.com/fiscus/fiscus/services/analytics-service/internal/repository"
	"github.com/fiscus/fiscus/services/analytics-service/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func main() {
	log := logger.New("analytics-service")
	cfg := config.Load()

	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		if err := migrate.Up(cfg.DatabaseURL, cfg.MigrationsPath); err != nil {
			log.Error("migration failed", "error", err)
			os.Exit(1)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := migrate.Up(cfg.DatabaseURL, cfg.MigrationsPath); err != nil {
		log.Error("migration failed", "error", err)
		os.Exit(1)
	}

	pool, err := pkgpostgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("database connect failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	redisClient, err := pkgredis.NewClient(cfg.RedisURL)
	if err != nil {
		log.Error("redis connect failed", "error", err)
		os.Exit(1)
	}
	defer redisClient.Close()

	store := repository.NewStore(pool)
	analyticsSvc := service.NewAnalyticsService(store, redisClient, cfg)
	analyticsHandler := handler.NewAnalyticsHandler(analyticsSvc)

	eventHandler := consumer.NewHandler(analyticsSvc, store, log)
	go func() {
		if err := eventHandler.Run(ctx, cfg.KafkaBrokers, cfg.KafkaGroupID); err != nil {
			log.Error("kafka consumer stopped", "error", err)
		}
	}()

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)
	r.Use(pkgmiddleware.RequestID)
	r.Mount("/", analyticsHandler.Routes())

	server := &http.Server{
		Addr:              fmt.Sprintf(":%s", cfg.Port),
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Info("server started", "port", cfg.Port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
	log.Info("server stopped")
}
