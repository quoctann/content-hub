package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/quoctann/content-hub/internal/domain"
)

func TestAccountRepoNotFound(t *testing.T) {
	repo := NewAccountRepo(newTestPool(t))
	ctx := context.Background()

	if _, err := repo.GetByID(ctx, 987654321); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByID error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetByUsername(ctx, "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByUsername error = %v, want ErrNotFound", err)
	}
}
