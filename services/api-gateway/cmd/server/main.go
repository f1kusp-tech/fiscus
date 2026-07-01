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
	pkgredis "github.com/fiscus/fiscus/pkg/redis"
	"github.com/fiscus/fiscus/services/api-gateway/internal/config"
	"github.com/fiscus/fiscus/services/api-gateway/internal/handler"
	gatewayjwt "github.com/fiscus/fiscus/services/api-gateway/internal/jwt"
	gwmiddleware "github.com/fiscus/fiscus/services/api-gateway/internal/middleware"
	"github.com/fiscus/fiscus/services/api-gateway/internal/proxy"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func main() {
	log := logger.New("api-gateway")

	cfg, err := config.Load()
	if err != nil {
		log.Error("config load failed", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	redisClient, err := pkgredis.NewClient(cfg.RedisURL)
	if err != nil {
		log.Error("redis connect failed", "error", err)
		os.Exit(1)
	}
	defer redisClient.Close()

	authProxy, err := proxy.New(cfg.AuthServiceURL, "/api/v1/auth")
	if err != nil {
		log.Error("auth proxy init failed", "error", err)
		os.Exit(1)
	}

	userProxy, err := proxy.New(cfg.UserServiceURL, "/api/v1")
	if err != nil {
		log.Error("user proxy init failed", "error", err)
		os.Exit(1)
	}

	ledgerProxy, err := proxy.New(cfg.LedgerServiceURL, "/api/v1")
	if err != nil {
		log.Error("ledger proxy init failed", "error", err)
		os.Exit(1)
	}

	budgetProxy, err := proxy.New(cfg.BudgetServiceURL, "/api/v1")
	if err != nil {
		log.Error("budget proxy init failed", "error", err)
		os.Exit(1)
	}

	analyticsProxy, err := proxy.New(cfg.AnalyticsServiceURL, "/api/v1")
	if err != nil {
		log.Error("analytics proxy init failed", "error", err)
		os.Exit(1)
	}

	notificationProxy, err := proxy.New(cfg.NotificationServiceURL, "/api/v1")
	if err != nil {
		log.Error("notification proxy init failed", "error", err)
		os.Exit(1)
	}

	validator := gatewayjwt.NewValidator(cfg.JWTSecret)
	blacklist := gwmiddleware.NewRedisBlacklist(redisClient)
	authMiddleware := gwmiddleware.Auth(validator, blacklist)

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)
	r.Use(pkgmiddleware.RequestID)
	r.Use(pkgmiddleware.CORS)
	r.Use(gwmiddleware.RateLimit(redisClient, cfg.RateLimitRPM))

	r.Get("/health", handler.Health)

	r.Route("/api/v1", func(r chi.Router) {
		r.Route("/auth", func(r chi.Router) {
			r.Post("/register", authProxy.ServeHTTP)
			r.Post("/login", authProxy.ServeHTTP)
			r.Post("/refresh", authProxy.ServeHTTP)
			r.Group(func(r chi.Router) {
				r.Use(authMiddleware)
				r.Post("/logout", authProxy.ServeHTTP)
			})
		})

		r.Group(func(r chi.Router) {
			r.Use(authMiddleware)
			r.Get("/me", userProxy.ServeHTTP)
			r.Patch("/me", userProxy.ServeHTTP)
			registerLedgerRoutes(r, ledgerProxy)
			registerBudgetRoutes(r, budgetProxy)
			registerAnalyticsRoutes(r, analyticsProxy)
			registerNotificationRoutes(r, notificationProxy)
		})
	})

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

func registerLedgerRoutes(r chi.Router, proxy http.Handler) {
	handle := proxy.ServeHTTP
	for _, prefix := range []string{"accounts", "categories", "transactions"} {
		path := "/" + prefix
		r.Route(path, func(r chi.Router) {
			r.HandleFunc("/", handle)
			r.HandleFunc("/*", handle)
		})
	}
	r.Post("/transfers", handle)
}

func registerBudgetRoutes(r chi.Router, proxy http.Handler) {
	handle := proxy.ServeHTTP
	r.Route("/budgets", func(r chi.Router) {
		r.HandleFunc("/", handle)
		r.HandleFunc("/*", handle)
	})
	r.Route("/goals", func(r chi.Router) {
		r.HandleFunc("/", handle)
		r.HandleFunc("/*", handle)
	})
}

func registerAnalyticsRoutes(r chi.Router, proxy http.Handler) {
	handle := proxy.ServeHTTP
	r.Route("/analytics", func(r chi.Router) {
		r.HandleFunc("/", handle)
		r.HandleFunc("/*", handle)
	})
}

func registerNotificationRoutes(r chi.Router, proxy http.Handler) {
	handle := proxy.ServeHTTP
	r.Get("/notifications", handle)
	r.Patch("/notifications/{id}/read", handle)
	r.Get("/preferences", handle)
	r.Patch("/preferences", handle)
}
