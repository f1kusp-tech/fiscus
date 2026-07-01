package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound = errors.New("not found")
)

type Profile struct {
	UserID          uuid.UUID
	DisplayName     *string
	AvatarURL       *string
	Timezone        string
	DefaultCurrency string
	Locale          string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type ProfileUpdate struct {
	DisplayName     *string
	Timezone        *string
	DefaultCurrency *string
	Locale          *string
}

type ProfileRepository interface {
	Create(ctx context.Context, profile *Profile) error
	GetByUserID(ctx context.Context, userID uuid.UUID) (*Profile, error)
	Update(ctx context.Context, userID uuid.UUID, update ProfileUpdate) (*Profile, error)
}

type EventRepository interface {
	IsProcessed(ctx context.Context, eventID uuid.UUID) (bool, error)
	Finish(ctx context.Context, eventID uuid.UUID, eventType string) error
	MarkProcessed(ctx context.Context, eventID uuid.UUID, eventType string) (bool, error)
}
