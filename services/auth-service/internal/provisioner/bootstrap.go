package provisioner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
)

type Bootstrap struct {
	user   *userClient
	ledger *ledgerClient
}

func NewBootstrap(userURL, ledgerURL, secret string) *Bootstrap {
	httpClient := &http.Client{Timeout: 5 * time.Second}
	return &Bootstrap{
		user:   &userClient{baseURL: userURL, secret: secret, client: httpClient},
		ledger: &ledgerClient{baseURL: ledgerURL, secret: secret, client: httpClient},
	}
}

func (b *Bootstrap) CreateProfile(ctx context.Context, userID uuid.UUID, email string) error {
	if err := b.user.createProfile(ctx, userID, email); err != nil {
		return err
	}
	return b.ledger.seedCategories(ctx, userID)
}

type userClient struct {
	baseURL string
	secret  string
	client  *http.Client
}

func (c *userClient) createProfile(ctx context.Context, userID uuid.UUID, email string) error {
	if c.baseURL == "" || c.secret == "" {
		return fmt.Errorf("user provisioner is not configured")
	}

	body, err := json.Marshal(map[string]string{
		"user_id": userID.String(),
		"email":   email,
	})
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	return postInternal(ctx, c.client, c.baseURL+"/internal/profiles", c.secret, body, "user-service")
}

type ledgerClient struct {
	baseURL string
	secret  string
	client  *http.Client
}

func (c *ledgerClient) seedCategories(ctx context.Context, userID uuid.UUID) error {
	if c.baseURL == "" || c.secret == "" {
		return fmt.Errorf("ledger provisioner is not configured")
	}

	body, err := json.Marshal(map[string]string{
		"user_id": userID.String(),
	})
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	return postInternal(ctx, c.client, c.baseURL+"/internal/categories/seed", c.secret, body, "ledger-service")
}

func postInternal(ctx context.Context, client *http.Client, url, secret string, body []byte, service string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Secret", secret)

	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("call %s: %w", service, err)
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusCreated || res.StatusCode == http.StatusOK {
		return nil
	}

	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	return fmt.Errorf("%s returned %d: %s", service, res.StatusCode, string(raw))
}
