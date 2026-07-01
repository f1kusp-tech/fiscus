package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"github.com/fiscus/fiscus/pkg/events"
	"github.com/fiscus/fiscus/services/auth-service/internal/domain"
	"github.com/fiscus/fiscus/pkg/jwt"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type ProfileProvisioner interface {
	CreateProfile(ctx context.Context, userID uuid.UUID, email string) error
}

const (
	maxLoginAttempts = 5
	bcryptCost       = 12
)

type AuthService struct {
	users       domain.UserRepository
	tokens      domain.TokenRepository
	outbox      domain.OutboxRepository
	blacklist   domain.TokenBlacklist
	limiter     domain.LoginLimiter
	jwt         *jwt.Manager
	provisioner ProfileProvisioner
}

func NewAuthService(
	users domain.UserRepository,
	tokens domain.TokenRepository,
	outbox domain.OutboxRepository,
	blacklist domain.TokenBlacklist,
	limiter domain.LoginLimiter,
	jwtManager *jwt.Manager,
	provisioner ProfileProvisioner,
) *AuthService {
	return &AuthService{
		users:       users,
		tokens:      tokens,
		outbox:      outbox,
		blacklist:   blacklist,
		limiter:     limiter,
		jwt:         jwtManager,
		provisioner: provisioner,
	}
}

func (s *AuthService) Register(ctx context.Context, email, password string) (domain.TokenPair, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if err := validateEmail(email); err != nil {
		return domain.TokenPair{}, err
	}
	if err := validatePassword(password); err != nil {
		return domain.TokenPair{}, err
	}

	exists, err := s.users.ExistsByEmail(ctx, email)
	if err != nil {
		return domain.TokenPair{}, err
	}
	if exists {
		return domain.TokenPair{}, domain.ErrEmailTaken
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return domain.TokenPair{}, fmt.Errorf("hash password: %w", err)
	}

	now := time.Now().UTC()
	user := &domain.User{
		ID:           uuid.New(),
		Email:        email,
		PasswordHash: string(hash),
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.users.Create(ctx, user); err != nil {
		return domain.TokenPair{}, err
	}

	rollback := func() {
		_ = s.users.Delete(ctx, user.ID)
	}

	if s.provisioner != nil {
		if err := s.provisioner.CreateProfile(ctx, user.ID, user.Email); err != nil {
			rollback()
			return domain.TokenPair{}, fmt.Errorf("create profile: %w", err)
		}
	}

	payload := events.UserRegisteredPayload{
		UserID: user.ID,
		Email:  user.Email,
	}
	envelope, err := events.NewEnvelope(events.TypeUserRegistered, "auth-service", user.ID, uuid.New(), payload)
	if err != nil {
		rollback()
		return domain.TokenPair{}, err
	}

	raw, err := json.Marshal(envelope)
	if err != nil {
		rollback()
		return domain.TokenPair{}, fmt.Errorf("marshal envelope: %w", err)
	}

	if err := s.outbox.Insert(ctx, envelope.EventID, envelope.EventType, raw); err != nil {
		rollback()
		return domain.TokenPair{}, err
	}

	pair, err := s.issueTokenPair(ctx, user)
	if err != nil {
		rollback()
		return domain.TokenPair{}, err
	}

	return pair, nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (domain.TokenPair, error) {
	email = strings.TrimSpace(strings.ToLower(email))

	attempts, err := s.limiter.Increment(ctx, email)
	if err != nil {
		return domain.TokenPair{}, err
	}
	if attempts > maxLoginAttempts {
		return domain.TokenPair{}, fmt.Errorf("too many login attempts")
	}

	user, err := s.users.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.TokenPair{}, domain.ErrInvalidCredentials
		}
		return domain.TokenPair{}, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return domain.TokenPair{}, domain.ErrInvalidCredentials
	}

	if err := s.limiter.Reset(ctx, email); err != nil {
		return domain.TokenPair{}, err
	}

	return s.issueTokenPair(ctx, user)
}

func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (domain.TokenPair, error) {
	hash := hashToken(refreshToken)
	stored, err := s.tokens.GetRefreshTokenByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.TokenPair{}, domain.ErrInvalidToken
		}
		return domain.TokenPair{}, err
	}

	if time.Now().UTC().After(stored.ExpiresAt) {
		return domain.TokenPair{}, domain.ErrInvalidToken
	}

	if err := s.tokens.RevokeRefreshToken(ctx, stored.ID); err != nil {
		return domain.TokenPair{}, err
	}

	user, err := s.users.GetByID(ctx, stored.UserID)
	if err != nil {
		return domain.TokenPair{}, err
	}

	return s.issueTokenPair(ctx, user)
}

func (s *AuthService) Logout(ctx context.Context, accessToken, refreshToken string) error {
	if refreshToken != "" {
		hash := hashToken(refreshToken)
		stored, err := s.tokens.GetRefreshTokenByHash(ctx, hash)
		if err == nil {
			_ = s.tokens.RevokeRefreshToken(ctx, stored.ID)
		}
	}

	if accessToken == "" {
		return nil
	}

	claims, err := s.jwt.ParseAccessToken(accessToken)
	if err != nil {
		return nil
	}

	ttl := int(time.Until(claims.ExpiresAt.Time).Seconds())
	if ttl > 0 {
		return s.blacklist.Blacklist(ctx, claims.ID, ttl)
	}
	return nil
}

func (s *AuthService) Introspect(ctx context.Context, accessToken string) (uuid.UUID, string, error) {
	claims, err := s.jwt.ParseAccessToken(accessToken)
	if err != nil {
		return uuid.Nil, "", domain.ErrInvalidToken
	}

	blacklisted, err := s.blacklist.IsBlacklisted(ctx, claims.ID)
	if err != nil {
		return uuid.Nil, "", err
	}
	if blacklisted {
		return uuid.Nil, "", domain.ErrTokenRevoked
	}

	return claims.UserID, claims.Email, nil
}

func (s *AuthService) issueTokenPair(ctx context.Context, user *domain.User) (domain.TokenPair, error) {
	access, _, expiresIn, err := s.jwt.GenerateAccessToken(user.ID, user.Email)
	if err != nil {
		return domain.TokenPair{}, err
	}

	refreshRaw, err := generateRefreshToken()
	if err != nil {
		return domain.TokenPair{}, err
	}

	now := time.Now().UTC()
	refresh := &domain.RefreshToken{
		ID:        uuid.New(),
		UserID:    user.ID,
		TokenHash: hashToken(refreshRaw),
		ExpiresAt: now.Add(s.jwt.RefreshTTL()),
		CreatedAt: now,
	}

	if err := s.tokens.CreateRefreshToken(ctx, refresh); err != nil {
		return domain.TokenPair{}, err
	}

	return domain.TokenPair{
		AccessToken:  access,
		RefreshToken: refreshRaw,
		ExpiresIn:    expiresIn,
	}, nil
}

func validateEmail(email string) error {
	if email == "" {
		return fmt.Errorf("email is required")
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return fmt.Errorf("invalid email")
	}
	return nil
}

func validatePassword(password string) error {
	if len(password) < 8 {
		return fmt.Errorf("password must be at least 8 characters")
	}

	var hasLetter, hasDigit bool
	for _, r := range password {
		if unicode.IsLetter(r) {
			hasLetter = true
		}
		if unicode.IsDigit(r) {
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return fmt.Errorf("password must contain letters and digits")
	}
	return nil
}

func generateRefreshToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate refresh token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
