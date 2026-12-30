package middleware

import (
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
)

type CSPOptions struct {
	DefaultSrc string
	ScriptSrc  string
	StyleSrc   string
	ImgSrc     string
	FontSrc    string
	ConnectSrc string
	FrameSrc   string
	MediaSrc   string
	ObjectSrc  string
}

func SecurityHeaders(opts CSPOptions) gin.HandlerFunc {
	csp := fmt.Sprintf(
		"default-src %s; script-src %s; style-src %s; img-src %s; font-src %s; connect-src %s; frame-src %s; media-src %s; object-src %s; frame-ancestors 'none'",
		buildDirective("'self'", opts.DefaultSrc),
		buildDirective("'self'", opts.ScriptSrc),
		buildDirective("'self' 'unsafe-inline'", opts.StyleSrc),
		buildDirective("'self' data: https:", opts.ImgSrc),
		buildDirective("'self'", opts.FontSrc),
		buildDirective("'self'", opts.ConnectSrc),
		buildDirective("", opts.FrameSrc),
		buildDirective("'self'", opts.MediaSrc),
		buildDirective("'none'", opts.ObjectSrc),
	)

	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		c.Header("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		c.Header("Content-Security-Policy", csp)
		c.Next()
	}
}

func buildDirective(base string, extra string) string {
	result := base
	if extra == "" {
		return result
	}
	for _, s := range strings.Split(extra, ",") {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			result += " " + trimmed
		}
	}
	return result
}
