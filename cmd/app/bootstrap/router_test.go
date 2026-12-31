package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/quoctann/content-hub/pkg/config"
	"github.com/quoctann/content-hub/pkg/server"
)

func TestOnlyLoginIsRateLimited(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	SetupRouter(server.NewGinRouter(engine), &Dependencies{Config: &config.Config{}})

	post := func(path string) int {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		return rec.Code
	}

	for i := range 5 {
		if got := post("/account/login"); got != http.StatusBadRequest {
			t.Fatalf("login #%d = %d, want 400 for an empty body", i+1, got)
		}
	}
	if got := post("/account/login"); got != http.StatusTooManyRequests {
		t.Errorf("login #6 = %d, want 429", got)
	}
	for i := range 6 {
		if got := post("/account/logout"); got != http.StatusOK {
			t.Errorf("logout #%d = %d, want 200", i+1, got)
		}
		if got := post("/account/refresh"); got != http.StatusUnauthorized {
			t.Errorf("refresh #%d = %d, want 401 without a cookie", i+1, got)
		}
	}
}
