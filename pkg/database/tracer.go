package database

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/tracelog"
)

// LoggerAdapter sends pgx trace events to a slog.Logger.
type LoggerAdapter struct {
	logger          *slog.Logger
	redactSensitive bool
}

// NewLoggerAdapter returns an adapter that, with redactSensitive, leaves out
// SQL, arguments and database error text.
func NewLoggerAdapter(l *slog.Logger, redactSensitive bool) *LoggerAdapter {
	return &LoggerAdapter{logger: l, redactSensitive: redactSensitive}
}

// Log implements the tracelog.Logger interface
func (l *LoggerAdapter) Log(ctx context.Context, level tracelog.LogLevel, msg string, data map[string]any) {
	attrs := traceLogAttrs(data, l.redactSensitive)
	if !l.redactSensitive {
		attrs = append(attrs, slog.String("security_warning", "SQL DEBUG LOGS CAN EXPOSE SENSITIVE DATA"))
	}
	l.logger.LogAttrs(ctx, slogLevel(level), msg, attrs...)
}

func slogLevel(level tracelog.LogLevel) slog.Level {
	switch level {
	case tracelog.LogLevelTrace, tracelog.LogLevelDebug:
		return slog.LevelDebug
	case tracelog.LogLevelWarn:
		return slog.LevelWarn
	case tracelog.LogLevelError:
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func traceLogAttrs(data map[string]any, redactSensitive bool) []slog.Attr {
	attrs := make([]slog.Attr, 0, len(data))
	for k, v := range data {
		if redactSensitive {
			switch k {
			case "args", "sql":
				continue
			case "err":
				attrs = append(attrs, slog.String("db_error", "database operation failed"))
				if err, ok := v.(error); ok {
					var pgErr *pgconn.PgError
					if errors.As(err, &pgErr) {
						attrs = append(attrs, slog.String("sqlstate", pgErr.Code))
					}
				}
				continue
			}
		}
		attrs = append(attrs, slog.Any(k, v))
	}
	return attrs
}
