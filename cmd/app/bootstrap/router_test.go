package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/quoctann/content-hub/pkg/config"
	"github.com/quoctann/content-hub/pkg/server"
	"github.com/quoctann/content-hub/pkg/token"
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

const testSecret = "test-only-secret-at-least-32-characters"

func newTestEngine(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.ReleaseMode) // no Swagger route, as in production
	t.Cleanup(func() { gin.SetMode(gin.TestMode) })
	engine := gin.New()
	cfg := &config.Config{Security: config.Security{JWTSecret: testSecret, JWTExpiry: time.Hour}}
	SetupRouter(server.NewGinRouter(engine), &Dependencies{Config: cfg})
	return engine
}

func TestRouteTable(t *testing.T) {
	var got []string
	for _, route := range newTestEngine(t).Routes() {
		got = append(got, route.Method+" "+route.Path)
	}
	slices.Sort(got)
	want := []string{
		"DELETE /admin/contents/:id",
		"DELETE /admin/contents/bulk-delete",
		"GET /admin/contents",
		"GET /admin/contents/:id",
		"GET /admin/media/limits",
		"GET /contents",
		"GET /health",
		"GET /health/live",
		"GET /health/ready",
		"HEAD /health",
		"PATCH /admin/contents/:id/hide",
		"POST /account/login",
		"POST /account/logout",
		"POST /account/refresh",
		"POST /admin/contents",
		"POST /admin/media",
		"PUT /admin/contents/:id",
	}
	if !slices.Equal(got, want) {
		t.Errorf("routes =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Every admin route must reject a request without a session, with a non-admin
// or refresh token, and a write without a CSRF token.
func TestAdminRoutesAreProtected(t *testing.T) {
	engine := newTestEngine(t)
	do := func(method, path, role string, kind token.Kind) int {
		req := httptest.NewRequest(method, strings.ReplaceAll(path, ":id", "1"), nil)
		if role != "" {
			raw, err := token.NewManager(testSecret).Issue(kind, token.Claims{AccountID: 1, Role: role}, time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			req.AddCookie(&http.Cookie{Name: "access_token", Value: raw})
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if !strings.HasPrefix(rec.Body.String(), `{"error":`) {
			t.Errorf("%s %s body = %q, want a JSON error", method, path, rec.Body)
		}
		return rec.Code
	}

	checked := 0
	for _, route := range engine.Routes() {
		if !strings.HasPrefix(route.Path, "/admin") {
			continue
		}
		checked++
		if got := do(route.Method, route.Path, "", ""); got != http.StatusUnauthorized {
			t.Errorf("%s %s without a session = %d, want 401", route.Method, route.Path, got)
		}
		if got := do(route.Method, route.Path, "admin", "refresh"); got != http.StatusUnauthorized {
			t.Errorf("%s %s with a refresh token = %d, want 401", route.Method, route.Path, got)
		}
		if got := do(route.Method, route.Path, "viewer", "access"); got != http.StatusForbidden {
			t.Errorf("%s %s as a viewer = %d, want 403", route.Method, route.Path, got)
		}
		if route.Method == http.MethodGet {
			continue
		}
		if got := do(route.Method, route.Path, "admin", "access"); got != http.StatusForbidden {
			t.Errorf("%s %s without a CSRF token = %d, want 403", route.Method, route.Path, got)
		}
	}
	if checked == 0 {
		t.Fatal("no admin routes found")
	}
}
