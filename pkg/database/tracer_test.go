package database

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestTraceLogAttrsRedactsSensitiveData(t *testing.T) {
	data := map[string]any{
		"sql": "SELECT 1", "args": []any{"secret"}, "pid": 7,
		"err": errors.Join(errors.New("secret detail"), &pgconn.PgError{Code: "42601"}),
	}
	got := map[string]string{}
	for _, attr := range traceLogAttrs(data, true) {
		got[attr.Key] = attr.Value.String()
	}
	want := map[string]string{"pid": "7", "db_error": "database operation failed", "sqlstate": "42601"}
	if len(got) != len(want) {
		t.Errorf("attrs = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if got := len(traceLogAttrs(data, false)); got != len(data) {
		t.Errorf("unredacted attrs = %d, want %d", got, len(data))
	}
}
