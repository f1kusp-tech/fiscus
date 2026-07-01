package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/fiscus/fiscus/pkg/defaults"
	"github.com/fiscus/fiscus/services/user-service/internal/domain"
	"github.com/google/uuid"
)

type ProfileService struct {
	profiles domain.ProfileRepository
}

func NewProfileService(profiles domain.ProfileRepository) *ProfileService {
	return &ProfileService{profiles: profiles}
}

func (s *ProfileService) GetProfile(ctx context.Context, userID uuid.UUID) (*domain.Profile, error) {
	return s.profiles.GetByUserID(ctx, userID)
}

func (s *ProfileService) UpdateProfile(ctx context.Context, userID uuid.UUID, update domain.ProfileUpdate) (*domain.Profile, error) {
	if update.DefaultCurrency != nil {
		currency := strings.ToUpper(strings.TrimSpace(*update.DefaultCurrency))
		if len(currency) != 3 {
			return nil, fmt.Errorf("default_currency must be ISO 4217 code")
		}
		update.DefaultCurrency = &currency
	}
	return s.profiles.Update(ctx, userID, update)
}

func (s *ProfileService) CreateDefaultProfile(ctx context.Context, userID uuid.UUID, email string) error {
	name := deriveDisplayName(email)
	now := time.Now().UTC()

	profile := &domain.Profile{
		UserID:          userID,
		DisplayName:     &name,
		Timezone:        defaults.Timezone,
		DefaultCurrency: defaults.Currency,
		Locale:          defaults.Locale,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	return s.profiles.Create(ctx, profile)
}

func deriveDisplayName(email string) string {
	parts := strings.Split(email, "@")
	if len(parts) > 0 && parts[0] != "" {
		return parts[0]
	}
	return "Пользователь"
}
