package repository

import (
	"context"
	"os"
	"testing"

	pkgpostgres "github.com/fiscus/fiscus/pkg/postgres"
	"github.com/google/uuid"
)

func TestSeedDefaultCategories_integration(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}

	ctx := context.Background()
	pool, err := pkgpostgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	store := NewStore(pool)
	userID := uuid.New()

	if err := store.SeedDefaultCategories(ctx, userID); err != nil {
		t.Fatalf("SeedDefaultCategories: %v", err)
	}

	categories, err := store.ListCategories(ctx, userID)
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	if len(categories) != 9 {
		t.Fatalf("expected 9 categories, got %d", len(categories))
	}
}
