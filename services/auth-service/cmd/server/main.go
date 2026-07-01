package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fiscus/fiscus/pkg/kafka"
	"github.com/fiscus/fiscus/pkg/logger"
	pkgmiddleware "github.com/fiscus/fiscus/pkg/middleware"
	pkgpostgres "github.com/fiscus/fiscus/pkg/postgres"
	pkgredis "github.com/fiscus/fiscus/pkg/redis"
	"github.com/fiscus/fiscus/services/auth-service/internal/config"
	"github.com/fiscus/fiscus/services/auth-service/internal/handler"
	authjwt "github.com/fiscus/fiscus/pkg/jwt"
	"github.com/fiscus/fiscus/services/auth-service/internal/migrate"
	"github.com/fiscus/fiscus/services/auth-service/internal/outbox"
	"github.com/fiscus/fiscus/services/auth-service/internal/provisioner"
	"github.com/fiscus/fiscus/services/auth-service/internal/repository"
	"github.com/fiscus/fiscus/services/auth-service/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func main() {
	log := logger.New("auth-service")

	cfg, err := config.Load()
	if err != nil {
		log.Error("config load failed", "error", err)
		os.Exit(1)
	}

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

	userRepo := repository.NewPostgresUserRepository(pool)
	tokenRepo := repository.NewPostgresTokenRepository(pool)
	outboxRepo := repository.NewPostgresOutboxRepository(pool)
	blacklist := repository.NewRedisTokenBlacklist(redisClient)
	limiter := repository.NewRedisLoginLimiter(redisClient)
	jwtManager := authjwt.NewManager(cfg.JWTSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL)
	userProvisioner := provisioner.NewBootstrap(cfg.UserServiceURL, cfg.LedgerServiceURL, cfg.InternalSecret)

	authSvc := service.NewAuthService(userRepo, tokenRepo, outboxRepo, blacklist, limiter, jwtManager, userProvisioner)
	authHandler := handler.NewAuthHandler(authSvc)

	producer := kafka.NewProducer(cfg.KafkaBrokers)
	defer producer.Close()

	worker := outbox.NewWorker(outboxRepo, producer, cfg.KafkaBrokers, log)
	go worker.Run(ctx)

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)
	r.Use(pkgmiddleware.RequestID)
	r.Mount("/", authHandler.Routes())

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
