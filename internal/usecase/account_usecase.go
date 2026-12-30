package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/quoctann/content-hub/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

type accountUsecase struct {
	repo           domain.AccountRepository
	jwtSecret      string
	jwtExpiry      time.Duration
	contextTimeout time.Duration
}

func NewAccountUsecase(repo domain.AccountRepository, jwtSecret string, jwtExpiry time.Duration) domain.AccountUsecase {
	return &accountUsecase{
		repo:      repo,
		jwtSecret: jwtSecret,
		jwtExpiry: jwtExpiry,
	}
}

// TODO: For future user onboarding, add failed_attempts and locked_until tracking
// to prevent brute-force attacks against specific accounts. Consider adding
// account lockout after N consecutive failed login attempts with a cooldown period.

func (u *accountUsecase) Login(ctx context.Context, username, password string) (*domain.Account, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	acc, err := requireActive(u.repo.GetByUsername(ctx, username))
	if err != nil {
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(acc.PasswordHash), []byte(password)); err != nil {
		return nil, domain.ErrUnauthorized
	}

	return acc, nil
}

func (u *accountUsecase) GetActive(ctx context.Context, id int64) (*domain.Account, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	return requireActive(u.repo.GetByID(ctx, id))
}

// requireActive turns a missing or locked account into ErrUnauthorized and
// passes other errors through, so an outage is not reported as bad credentials.
func requireActive(acc *domain.Account, err error) (*domain.Account, error) {
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}
	if !acc.IsActive {
		return nil, domain.ErrUnauthorized
	}
	return acc, nil
}
