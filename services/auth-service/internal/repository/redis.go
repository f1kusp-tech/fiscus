package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/fiscus/fiscus/services/auth-service/internal/domain"
	goredis "github.com/redis/go-redis/v9"
)

type RedisTokenBlacklist struct {
	client *goredis.Client
}

func NewRedisTokenBlacklist(client *goredis.Client) *RedisTokenBlacklist {
	return &RedisTokenBlacklist{client: client}
}

func (r *RedisTokenBlacklist) Blacklist(ctx context.Context, jti string, ttlSeconds int) error {
	key := "auth:blacklist:" + jti
	return r.client.Set(ctx, key, "1", time.Duration(ttlSeconds)*time.Second).Err()
}

func (r *RedisTokenBlacklist) IsBlacklisted(ctx context.Context, jti string) (bool, error) {
	key := "auth:blacklist:" + jti
	n, err := r.client.Exists(ctx, key).Result()
	if err != nil {
		return false, fmt.Errorf("check blacklist: %w", err)
	}
	return n > 0, nil
}

type RedisLoginLimiter struct {
	client *goredis.Client
}

func NewRedisLoginLimiter(client *goredis.Client) *RedisLoginLimiter {
	return &RedisLoginLimiter{client: client}
}

func (r *RedisLoginLimiter) Increment(ctx context.Context, email string) (int64, error) {
	key := "auth:login_attempts:" + email
	pipe := r.client.Pipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, 15*time.Minute)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, fmt.Errorf("increment login attempts: %w", err)
	}
	return incr.Val(), nil
}

func (r *RedisLoginLimiter) Reset(ctx context.Context, email string) error {
	key := "auth:login_attempts:" + email
	return r.client.Del(ctx, key).Err()
}

var _ domain.TokenBlacklist = (*RedisTokenBlacklist)(nil)
var _ domain.LoginLimiter = (*RedisLoginLimiter)(nil)
