package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func decode(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("log line %q: %v", buf, err)
	}
	return entry
}

func TestLoggerFields(t *testing.T) {
	ctx := WithClientInfo(WithRequestID(context.Background(), "req-1"),
		ClientInfo{IP: "198.51.100.1", Country: "US", Ray: "abc123-SJC"})
	var stdout, stderr bytes.Buffer
	New("info", &stdout, &stderr).ErrorContext(ctx, "boom", Err(errors.New("db down")), slog.Duration("time", time.Second))

	if stdout.Len() != 0 {
		t.Errorf("error written to stdout: %s", &stdout)
	}
	entry := decode(t, &stderr)
	for key, want := range map[string]any{
		"level": "error", "msg": "boom", "error": "db down", "request_id": "req-1",
		"client_ip": "198.51.100.1", "cf_country": "US", "cf_ray": "abc123-SJC",
		"time": float64(time.Second),
	} {
		if entry[key] != want {
			t.Errorf("%s = %v, want %v", key, entry[key], want)
		}
	}
	if _, err := time.Parse(time.RFC3339Nano, entry["timestamp"].(string)); err != nil {
		t.Errorf("timestamp: %v", err)
	}
	if caller, _ := entry["caller"].(string); !strings.HasPrefix(caller, "logger/logger_test.go:") {
		t.Errorf("caller = %q", caller)
	}
}

func TestLevelFiltersApplicationLogOnly(t *testing.T) {
	var stdout, stderr bytes.Buffer
	New("error", &stdout, &stderr).Warn("hidden")
	if stdout.Len()+stderr.Len() != 0 {
		t.Errorf("warn logged at level error: %s%s", &stdout, &stderr)
	}

	NewAccess("svc", "prod", &stdout, &stderr).Info("http_request")
	entry := decode(t, &stdout)
	if entry["service"] != "svc" || entry["env"] != "prod" || entry["level"] != "info" {
		t.Errorf("access entry = %v", entry)
	}
	if _, ok := entry["caller"]; ok {
		t.Error("access entry has a caller")
	}
}
