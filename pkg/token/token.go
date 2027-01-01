// Package token issues and verifies the signed tokens behind a login session.
package token

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const issuer = "content-hub"

// Kind keeps a long-lived refresh token from being used as an access token.
type Kind string

const (
	Access  Kind = "access"
	Refresh Kind = "refresh"
)

// ErrInvalid is returned for a token that is malformed, expired, wrongly signed
// or of another kind.
var ErrInvalid = errors.New("invalid token")

// Claims identifies the account a token was issued to.
type Claims struct {
	AccountID int64
	Role      string
}

type jwtClaims struct {
	jwt.RegisteredClaims
	Role      string `json:"role"`
	TokenType Kind   `json:"token_type"`
}

// Manager signs and verifies tokens with one HMAC secret.
type Manager struct {
	secret []byte
}

func NewManager(secret string) *Manager {
	return &Manager{secret: []byte(secret)}
}

// Issue signs a token of the given kind that expires after ttl.
func (m *Manager) Issue(kind Kind, claims Claims, ttl time.Duration) (string, error) {
	now := time.Now()
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwtClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(claims.AccountID, 10),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    issuer,
		},
		Role:      claims.Role,
		TokenType: kind,
	}).SignedString(m.secret)
	if err != nil {
		return "", fmt.Errorf("sign %s token: %w", kind, err)
	}
	return signed, nil
}

// Verify returns the claims of a valid token of the given kind, or ErrInvalid.
func (m *Manager) Verify(kind Kind, raw string) (Claims, error) {
	var claims jwtClaims
	_, err := jwt.ParseWithClaims(raw, &claims,
		func(*jwt.Token) (any, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return Claims{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if claims.TokenType != kind {
		return Claims{}, fmt.Errorf("%w: got a %q token, want %q", ErrInvalid, claims.TokenType, kind)
	}
	accountID, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil {
		return Claims{}, fmt.Errorf("%w: bad subject", ErrInvalid)
	}
	return Claims{AccountID: accountID, Role: claims.Role}, nil
}
