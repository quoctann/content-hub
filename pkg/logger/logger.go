// Package logger configures structured JSON logging on top of log/slog.
package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strings"

	"go.opentelemetry.io/otel/trace"
)

// New returns the application logger. An unknown level means info.
func New(level string, stdout, stderr io.Writer) *slog.Logger {
	minLevel := slog.LevelInfo
	_ = minLevel.UnmarshalText([]byte(level))
	return newLogger(stdout, stderr, &slog.HandlerOptions{
		Level:       minLevel,
		AddSource:   true,
		ReplaceAttr: renameBuiltins,
	})
}

// NewAccess returns the logger for HTTP access lines. It ignores the
// application log level: production logs only errors there, but every request
// must still be recorded.
func NewAccess(serviceName, appEnv string, stdout, stderr io.Writer) *slog.Logger {
	return newLogger(stdout, stderr, &slog.HandlerOptions{
		Level:       slog.LevelInfo,
		ReplaceAttr: renameBuiltins,
	}).With("service", serviceName, "env", appEnv)
}

func newLogger(stdout, stderr io.Writer, opts *slog.HandlerOptions) *slog.Logger {
	return slog.New(&handler{
		out: slog.NewJSONHandler(stdout, opts),
		err: slog.NewJSONHandler(stderr, opts),
	})
}

// Err is the attribute under which errors are logged.
func Err(err error) slog.Attr { return slog.Any("error", err) }

// handler adds request correlation fields from the context and sends errors to
// stderr, everything else to stdout.
type handler struct {
	out, err slog.Handler
}

func (h *handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.out.Enabled(ctx, level)
}

func (h *handler) Handle(ctx context.Context, record slog.Record) error {
	record.AddAttrs(correlationAttrs(ctx)...)
	if record.Level >= slog.LevelError {
		return h.err.Handle(ctx, record)
	}
	return h.out.Handle(ctx, record)
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &handler{out: h.out.WithAttrs(attrs), err: h.err.WithAttrs(attrs)}
}

func (h *handler) WithGroup(name string) slog.Handler {
	return &handler{out: h.out.WithGroup(name), err: h.err.WithGroup(name)}
}

// renameBuiltins keeps the field names that log queries rely on: timestamp,
// lowercase level, and caller as "dir/file.go:line". It checks the value type
// because callers may log their own "time" or "level" fields.
func renameBuiltins(groups []string, attr slog.Attr) slog.Attr {
	if len(groups) > 0 {
		return attr
	}
	switch attr.Key {
	case slog.TimeKey:
		if attr.Value.Kind() == slog.KindTime {
			attr.Key = "timestamp"
		}
	case slog.LevelKey:
		if level, ok := attr.Value.Any().(slog.Level); ok {
			attr.Value = slog.StringValue(strings.ToLower(level.String()))
		}
	case slog.SourceKey:
		if source, ok := attr.Value.Any().(*slog.Source); ok {
			dir, file := filepath.Split(source.File)
			caller := fmt.Sprintf("%s/%s:%d", filepath.Base(dir), file, source.Line)
			return slog.String("caller", caller)
		}
	}
	return attr
}

// correlationAttrs describes the request and trace that ctx belongs to.
func correlationAttrs(ctx context.Context) []slog.Attr {
	var attrs []slog.Attr
	add := func(key, value string) {
		if value != "" {
			attrs = append(attrs, slog.String(key, value))
		}
	}

	add("request_id", RequestIDFromContext(ctx))
	client := ClientInfoFromContext(ctx)
	add("client_ip", client.IP)
	add("cf_country", client.Country)
	add("cf_ray", client.Ray)
	if span := trace.SpanContextFromContext(ctx); span.IsValid() {
		add("trace_id", span.TraceID().String())
		add("span_id", span.SpanID().String())
	}
	return attrs
}
