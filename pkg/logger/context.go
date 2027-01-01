package logger

import "context"

const RequestIDKey = "request_id"

type contextKey string

const (
	requestIDContextKey  contextKey = RequestIDKey
	clientInfoContextKey contextKey = "client_info"
)

// ClientInfo contains the validated client address and optional Cloudflare metadata.
type ClientInfo struct {
	IP      string
	Country string
	Ray     string
}

func WithClientInfo(ctx context.Context, info ClientInfo) context.Context {
	return context.WithValue(ctx, clientInfoContextKey, info)
}

func ClientInfoFromContext(ctx context.Context) ClientInfo {
	info, _ := ctx.Value(clientInfoContextKey).(ClientInfo)
	return info
}

// WithRequestID adds a request ID to a context for structured logging.
func WithRequestID(ctx context.Context, requestID string) context.Context {
	if requestID == "" {
		return ctx
	}
	return context.WithValue(ctx, requestIDContextKey, requestID)
}

// RequestIDFromContext returns the request ID stored in ctx.
func RequestIDFromContext(ctx context.Context) string {
	requestID, _ := ctx.Value(requestIDContextKey).(string)
	return requestID
}
