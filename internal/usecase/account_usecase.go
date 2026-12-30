package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/quoctann/content-hub/internal/domain"
	"github.com/quoctann/content-hub/pkg/token"
	"golang.org/x/crypto/bcrypt"
)

const (
	accountTimeout = 5 * time.Second
	// refreshTTLFactor makes a refresh token outlive its access token.
	refreshTTLFactor = 7
)

type accountUsecase struct {
	repo      domain.AccountRepository
	tokens    *token.Manager
	accessTTL time.Duration
}

func NewAccountUsecase(repo domain.AccountRepository, tokens *token.Manager, accessTTL time.Duration) domain.AccountUsecase {
	return &accountUsecase{repo: repo, tokens: tokens, accessTTL: accessTTL}
}

// TODO: For future user onboarding, add failed_attempts and locked_until tracking
// to prevent brute-force attacks against specific accounts. Consider adding
// account lockout after N consecutive failed login attempts with a cooldown period.

func (u *accountUsecase) Login(ctx context.Context, username, password string) (*domain.Session, error) {
	ctx, cancel := context.WithTimeout(ctx, accountTimeout)
	defer cancel()

	acc, err := requireActive(u.repo.GetByUsername(ctx, username))
	if err != nil {
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(acc.PasswordHash), []byte(password)); err != nil {
		return nil, domain.ErrUnauthorized
	}

	session, err := u.newSession(acc)
	if err != nil {
		return nil, err
	}
	session.RefreshTTL = refreshTTLFactor * u.accessTTL
	session.RefreshToken, err = u.tokens.Issue(token.Refresh, claimsOf(acc), session.RefreshTTL)
	if err != nil {
		return nil, err
	}
	return session, nil
}

func (u *accountUsecase) Refresh(ctx context.Context, refreshToken string) (*domain.Session, error) {
	ctx, cancel := context.WithTimeout(ctx, accountTimeout)
	defer cancel()

	claims, err := u.tokens.Verify(token.Refresh, refreshToken)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrUnauthorized, err)
	}
	// The token outlives changes to the account, so check its current state.
	acc, err := requireActive(u.repo.GetByID(ctx, claims.AccountID))
	if err != nil {
		return nil, err
	}
	return u.newSession(acc)
}

func (u *accountUsecase) newSession(acc *domain.Account) (*domain.Session, error) {
	accessToken, err := u.tokens.Issue(token.Access, claimsOf(acc), u.accessTTL)
	if err != nil {
		return nil, err
	}
	return &domain.Session{AccessToken: accessToken, AccessTTL: u.accessTTL}, nil
}

func claimsOf(acc *domain.Account) token.Claims {
	return token.Claims{AccountID: acc.ID, Role: acc.Role}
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
