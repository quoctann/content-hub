package middleware

import (
	"github.com/quoctann/content-hub/pkg/server"
	"github.com/quoctann/content-hub/pkg/token"
)

// AccessTokenCookie holds the access token of a signed-in admin.
const AccessTokenCookie = "access_token"

// RequireAdmin lets through requests carrying a valid admin access token.
func RequireAdmin(tokens *token.Manager) server.MiddlewareFunc {
	return func(c server.Context) (server.Context, error) {
		raw, err := c.Cookie(AccessTokenCookie)
		if err != nil || raw == "" {
			return nil, server.Error401("missing access token")
		}
		claims, err := tokens.Verify(token.Access, raw)
		if err != nil {
			return nil, server.Error401("invalid token")
		}
		if claims.Role != "admin" {
			return nil, server.Error403("forbidden")
		}
		return c, nil
	}
}
