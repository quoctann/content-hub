package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/quoctann/content-hub/internal/domain"
)

type accountRepo struct {
	db *pgxpool.Pool
}

func NewAccountRepo(db *pgxpool.Pool) domain.AccountRepository {
	return &accountRepo{
		db: db,
	}
}

const accountColumns = "id, username, password_hash, role, is_active, created_at, updated_at"

func scanAccount(row pgx.Row) (*domain.Account, error) {
	var acc domain.Account
	err := row.Scan(
		&acc.ID, &acc.Username, &acc.PasswordHash,
		&acc.Role, &acc.IsActive, &acc.CreatedAt, &acc.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &acc, nil
}

func (r *accountRepo) GetByID(ctx context.Context, id int64) (*domain.Account, error) {
	acc, err := scanAccount(r.db.QueryRow(ctx, "SELECT "+accountColumns+" FROM account WHERE id = $1", id))
	if err != nil {
		return nil, fmt.Errorf("failed to get account: %w", err)
	}
	return acc, nil
}

func (r *accountRepo) GetByUsername(ctx context.Context, username string) (*domain.Account, error) {
	acc, err := scanAccount(r.db.QueryRow(ctx, "SELECT "+accountColumns+" FROM account WHERE username = $1", username))
	if err != nil {
		return nil, fmt.Errorf("failed to get account by username: %w", err)
	}
	return acc, nil
}
