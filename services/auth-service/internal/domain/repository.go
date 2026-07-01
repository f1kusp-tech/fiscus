package domain

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

var (
	ErrNotFound       = errors.New("not found")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrEmailTaken     = errors.New("email already registered")
	ErrInvalidToken   = errors.New("invalid token")
	ErrTokenRevoked   = errors.New("token revoked")
)

type UserRepository interface {
	Create(ctx context.Context, user *User) error
	Delete(ctx context.Context, id uuid.UUID) error
	GetByEmail(ctx context.Context, email string) (*User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*User, error)
	ExistsByEmail(ctx context.Context, email string) (bool, error)
}

type TokenRepository interface {
	CreateRefreshToken(ctx context.Context, token *RefreshToken) error
	GetRefreshTokenByHash(ctx context.Context, hash string) (*RefreshToken, error)
	RevokeRefreshToken(ctx context.Context, id uuid.UUID) error
}

type OutboxRepository interface {
	Insert(ctx context.Context, eventID uuid.UUID, eventType string, payload []byte) error
	GetUnpublished(ctx context.Context, limit int) ([]OutboxMessage, error)
	MarkPublished(ctx context.Context, id uuid.UUID) error
}

type TokenBlacklist interface {
	Blacklist(ctx context.Context, jti string, ttlSeconds int) error
	IsBlacklisted(ctx context.Context, jti string) (bool, error)
}

type LoginLimiter interface {
	Increment(ctx context.Context, email string) (int64, error)
	Reset(ctx context.Context, email string) error
}
