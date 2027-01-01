package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/quoctann/content-hub/pkg/token"
)

// AccessTokenCookie holds the access token of a signed-in admin.
const AccessTokenCookie = "access_token"

// RequireAdmin lets through requests carrying a valid admin access token.
func RequireAdmin(tokens *token.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, err := c.Cookie(AccessTokenCookie)
		if err != nil || raw == "" {
			abort(c, http.StatusUnauthorized, "missing access token")
			return
		}
		claims, err := tokens.Verify(token.Access, raw)
		if err != nil {
			abort(c, http.StatusUnauthorized, "invalid token")
			return
		}
		if claims.Role != "admin" {
			abort(c, http.StatusForbidden, "forbidden")
			return
		}
		c.Next()
	}
}

// abort stops the handler chain with a JSON error.
func abort(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": message})
}
