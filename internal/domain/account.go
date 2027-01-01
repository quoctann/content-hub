package domain

import (
	"context"
	"time"
)

type Account struct {
	ID           int64      `json:"id"`
	Username     string     `json:"username"`
	PasswordHash string     `json:"-"`
	Role         string     `json:"role"`
	IsActive     bool       `json:"is_active"`
	CreatedAt    *time.Time `json:"created_at"`
	UpdatedAt    *time.Time `json:"updated_at"`
}

type AccountRepository interface {
	GetByID(ctx context.Context, id int64) (*Account, error)
	GetByUsername(ctx context.Context, username string) (*Account, error)
}

// Session is what a signed-in client holds. RefreshToken is empty when only the
// access token was renewed.
type Session struct {
	AccessToken  string
	AccessTTL    time.Duration
	RefreshToken string
	RefreshTTL   time.Duration
}

// AccountUsecase methods return ErrUnauthorized for bad credentials and for an
// account that is gone or locked.
type AccountUsecase interface {
	Login(ctx context.Context, username, password string) (*Session, error)
	// Refresh renews the access token; the refresh token stays the same.
	Refresh(ctx context.Context, refreshToken string) (*Session, error)
}
