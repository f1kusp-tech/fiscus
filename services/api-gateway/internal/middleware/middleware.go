package middleware

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/fiscus/fiscus/pkg/httputil"
	pkgmiddleware "github.com/fiscus/fiscus/pkg/middleware"
	gatewayjwt "github.com/fiscus/fiscus/services/api-gateway/internal/jwt"
	goredis "github.com/redis/go-redis/v9"
)

type TokenBlacklist interface {
	IsBlacklisted(ctx context.Context, jti string) (bool, error)
}

type RedisBlacklist struct {
	client *goredis.Client
}

func NewRedisBlacklist(client *goredis.Client) *RedisBlacklist {
	return &RedisBlacklist{client: client}
}

func (r *RedisBlacklist) IsBlacklisted(ctx context.Context, jti string) (bool, error) {
	n, err := r.client.Exists(ctx, "auth:blacklist:"+jti).Result()
	if err != nil {
		return false, fmt.Errorf("check blacklist: %w", err)
	}
	return n > 0, nil
}

func Auth(validator *gatewayjwt.Validator, blacklist TokenBlacklist) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := extractBearer(r.Header.Get("Authorization"))
			if token == "" {
				requestID := pkgmiddleware.GetRequestID(r.Context())
				httputil.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "missing token", requestID)
				return
			}

			userID, _, jti, err := validator.Validate(token)
			if err != nil {
				requestID := pkgmiddleware.GetRequestID(r.Context())
				httputil.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid token", requestID)
				return
			}

			blacklisted, err := blacklist.IsBlacklisted(r.Context(), jti)
			if err != nil {
				requestID := pkgmiddleware.GetRequestID(r.Context())
				httputil.WriteError(w, http.StatusInternalServerError, "INTERNAL", "internal server error", requestID)
				return
			}
			if blacklisted {
				requestID := pkgmiddleware.GetRequestID(r.Context())
				httputil.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "token revoked", requestID)
				return
			}

			r.Header.Set("X-User-ID", userID)
			next.ServeHTTP(w, r)
		})
	}
}

func RateLimit(client *goredis.Client, rpm int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := r.RemoteAddr
			if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
				ip = strings.Split(forwarded, ",")[0]
			}

			key := "gw:ratelimit:" + strings.TrimSpace(ip)
			ctx := r.Context()

			count, err := client.Incr(ctx, key).Result()
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			if count == 1 {
				_ = client.Expire(ctx, key, time.Minute).Err()
			}

			if int(count) > rpm {
				requestID := pkgmiddleware.GetRequestID(r.Context())
				httputil.WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "rate limit exceeded", requestID)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func extractBearer(header string) string {
	if header == "" {
		return ""
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
		return ""
	}
	return parts[1]
}
