package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// CSRFProtection rejects writes whose X-CSRF-Token header does not match the
// csrf_token cookie (double submit).
func CSRFProtection() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}

		cookie, err := c.Cookie("csrf_token")
		if err != nil || cookie == "" {
			abort(c, http.StatusForbidden, "missing csrf token")
			return
		}
		header := c.GetHeader("X-CSRF-Token")
		if header == "" {
			abort(c, http.StatusForbidden, "missing csrf token header")
			return
		}
		if cookie != header {
			abort(c, http.StatusForbidden, "csrf token mismatch")
			return
		}
		c.Next()
	}
}
