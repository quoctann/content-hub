package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/quoctann/content-hub/pkg/logger"
	"go.opentelemetry.io/otel/trace"
)

// AccessLog writes one JSON line per request.
func AccessLog(serviceName string) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		path := c.FullPath()
		if path == "" {
			path = "unmatched"
		}
		entry := map[string]interface{}{
			"timestamp":  time.Now().Format(time.RFC3339Nano),
			"level":      "info",
			"service":    serviceName,
			"env":        os.Getenv("APP_ENV"),
			"msg":        "http_request",
			"status":     c.Writer.Status(),
			"latency_ms": float64(time.Since(start).Microseconds()) / 1000,
			"method":     c.Request.Method,
			"path":       path,
			"body_size":  c.Writer.Size(),
		}

		addCorrelationFields(entry, c.Request.Context())
		if errs := c.Errors.String(); errs != "" {
			entry["error"] = errs
		}
		if c.Writer.Status() >= http.StatusInternalServerError {
			entry["level"] = "error"
			writeJSONLog(os.Stderr, entry)
			return
		}

		writeJSONLog(os.Stdout, entry)
	}
}

// Recovery logs a panic and responds with a 500.
func Recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered interface{}) {
		entry := map[string]interface{}{
			"timestamp":  time.Now().Format(time.RFC3339Nano),
			"level":      "error",
			"msg":        "panic_recovered",
			"error":      fmt.Sprint(recovered),
			"method":     c.Request.Method,
			"path":       c.Request.URL.Path,
			"stacktrace": string(debug.Stack()),
		}
		addCorrelationFields(entry, c.Request.Context())
		writeJSONLog(os.Stderr, entry)
		c.AbortWithStatus(http.StatusInternalServerError)
	})
}

func writeJSONLog(file *os.File, entry map[string]interface{}) {
	encoded, err := json.Marshal(entry)
	if err != nil {
		return
	}
	_, _ = file.Write(append(encoded, '\n'))
}

func addCorrelationFields(entry map[string]interface{}, ctx context.Context) {
	if requestID := logger.RequestIDFromContext(ctx); requestID != "" {
		entry["request_id"] = requestID
	}
	client := logger.ClientInfoFromContext(ctx)
	if client.IP != "" {
		entry["client_ip"] = client.IP
	}
	if client.Country != "" {
		entry["cf_country"] = client.Country
	}
	if client.Ray != "" {
		entry["cf_ray"] = client.Ray
	}
	if spanContext := trace.SpanContextFromContext(ctx); spanContext.IsValid() {
		entry["trace_id"] = spanContext.TraceID().String()
		entry["span_id"] = spanContext.SpanID().String()
	}
}
