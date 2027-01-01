package middleware

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/quoctann/content-hub/pkg/logger"
)

func TestAccessLog(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		path      string
		status    float64
		level     string
		wantPath  string
		wantPanic bool
	}{
		{"/items/1", 200, "info", "/items/:id", false},
		{"/missing", 404, "info", "unmatched", false},
		{"/fail", 500, "error", "/fail", false},
		{"/panic", 500, "error", "/panic", true},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			l := logger.NewAccess("svc", "prod", &stdout, &stderr)
			engine := gin.New()
			engine.Use(RequestIDMiddleware(), ClientInfoMiddleware(), AccessLog(l), Recovery(l))
			engine.GET("/items/:id", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
			engine.GET("/fail", func(c *gin.Context) { c.Status(http.StatusInternalServerError) })
			engine.GET("/panic", func(*gin.Context) { panic("boom") })
			engine.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tt.path, nil))

			out := &stdout
			if tt.level == "error" {
				out = &stderr
			}
			lines := bytes.Split(bytes.TrimSpace(out.Bytes()), []byte("\n"))
			entries := make([]map[string]any, len(lines))
			for i, line := range lines {
				if err := json.Unmarshal(line, &entries[i]); err != nil {
					t.Fatalf("line %q: %v", line, err)
				}
			}

			access := entries[len(entries)-1]
			for key, want := range map[string]any{
				"msg": "http_request", "status": tt.status, "level": tt.level, "path": tt.wantPath,
				"method": "GET", "service": "svc", "env": "prod", "client_ip": "192.0.2.1",
			} {
				if access[key] != want {
					t.Errorf("%s = %v, want %v", key, access[key], want)
				}
			}
			for _, key := range []string{"timestamp", "latency_ms", "body_size", "request_id"} {
				if _, ok := access[key]; !ok {
					t.Errorf("missing %s", key)
				}
			}
			if tt.wantPanic {
				if len(entries) != 2 || entries[0]["msg"] != "panic_recovered" || entries[0]["error"] != "boom" || entries[0]["request_id"] == nil {
					t.Errorf("panic entry = %v", entries[0])
				}
			}
		})
	}
}
