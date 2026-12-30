package token

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestVerify(t *testing.T) {
	m := NewManager("secret")
	want := Claims{AccountID: 7, Role: "admin"}
	issue := func(m *Manager, kind Kind, ttl time.Duration) string {
		raw, err := m.Issue(kind, want, ttl)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	sign := func(claims jwtClaims, method jwt.SigningMethod, key any) string {
		raw, err := jwt.NewWithClaims(method, claims).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	valid := jwt.RegisteredClaims{Subject: "7", Issuer: issuer, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}
	otherIssuer, noExpiry := valid, valid
	otherIssuer.Issuer = "someone-else"
	noExpiry.ExpiresAt = nil

	if got, err := m.Verify(Access, issue(m, Access, time.Hour)); err != nil || got != want {
		t.Errorf("Verify() = %+v, %v, want %+v", got, err, want)
	}

	invalid := map[string]string{
		"garbage":      "x.y.z",
		"expired":      issue(m, Access, -time.Hour),
		"wrong kind":   issue(m, Refresh, time.Hour),
		"wrong secret": issue(NewManager("other"), Access, time.Hour),
		"wrong issuer": sign(jwtClaims{otherIssuer, "admin", Access}, jwt.SigningMethodHS256, []byte("secret")),
		"no expiry":    sign(jwtClaims{noExpiry, "admin", Access}, jwt.SigningMethodHS256, []byte("secret")),
		"unsigned":     sign(jwtClaims{valid, "admin", Access}, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType),
	}
	for name, raw := range invalid {
		if _, err := m.Verify(Access, raw); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
}
