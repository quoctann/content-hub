package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"github.com/quoctann/content-hub/internal/domain"
	"github.com/quoctann/content-hub/internal/usecase"
	"github.com/quoctann/content-hub/pkg/config"
	"github.com/quoctann/content-hub/pkg/logger"
	"github.com/quoctann/content-hub/pkg/middleware"
	"github.com/quoctann/content-hub/pkg/server"
)

const testJWTSecret = "test-only-secret-at-least-32-characters"

// fakeAccountRepo serves a single account, or err when set.
type fakeAccountRepo struct {
	domain.AccountRepository
	account *domain.Account
	err     error
}

func (r *fakeAccountRepo) get() (*domain.Account, error) {
	if r.err != nil {
		return nil, r.err
	}
	if r.account == nil {
		return nil, domain.ErrNotFound
	}
	return r.account, nil
}

func (r *fakeAccountRepo) GetByID(context.Context, int64) (*domain.Account, error) { return r.get() }
func (r *fakeAccountRepo) GetByUsername(context.Context, string) (*domain.Account, error) {
	return r.get()
}

func testLogger(t *testing.T) logger.ILogger {
	t.Helper()
	l, err := logger.NewZapLogger("test", "fatal")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func newAccountEngine(t *testing.T, repo domain.AccountRepository) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{Security: config.Security{JWTSecret: testJWTSecret, JWTExpiry: time.Hour}}
	h := &AccountHandler{
		AUsecase: usecase.NewAccountUsecase(repo, testJWTSecret, time.Hour),
		Config:   cfg,
		Logger:   testLogger(t),
	}
	engine := gin.New()
	r := server.NewGinRouter(engine)
	r.POST("/login", h.Login)
	r.POST("/refresh", h.Refresh)
	return engine
}

func testAccount(t *testing.T, active bool) *domain.Account {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("right"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return &domain.Account{ID: 7, Username: "u", PasswordHash: string(hash), Role: "admin", IsActive: active}
}

func TestLoginStatus(t *testing.T) {
	tests := []struct {
		name     string
		repo     *fakeAccountRepo
		password string
		want     int
	}{
		{"success", &fakeAccountRepo{account: testAccount(t, true)}, "right", http.StatusOK},
		{"wrong password", &fakeAccountRepo{account: testAccount(t, true)}, "wrong", http.StatusUnauthorized},
		{"locked", &fakeAccountRepo{account: testAccount(t, false)}, "right", http.StatusUnauthorized},
		{"unknown user", &fakeAccountRepo{}, "right", http.StatusUnauthorized},
		{"database down", &fakeAccountRepo{err: errors.New("db down")}, "right", http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"username":"u","password":"`+tt.password+`"}`))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			newAccountEngine(t, tt.repo).ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestRefreshStatus(t *testing.T) {
	tests := []struct {
		name      string
		repo      *fakeAccountRepo
		tokenType string
		want      int
	}{
		{"active", &fakeAccountRepo{account: testAccount(t, true)}, "refresh", http.StatusOK},
		{"locked", &fakeAccountRepo{account: testAccount(t, false)}, "refresh", http.StatusUnauthorized},
		{"deleted", &fakeAccountRepo{}, "refresh", http.StatusUnauthorized},
		{"database down", &fakeAccountRepo{err: errors.New("db down")}, "refresh", http.StatusInternalServerError},
		{"access token", &fakeAccountRepo{account: testAccount(t, true)}, "access", http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := refresh(t, tt.repo, tt.tokenType, "admin")
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
			if tt.want != http.StatusOK && len(rec.Result().Cookies()) != 0 {
				t.Errorf("rejected refresh set cookies: %v", rec.Result().Cookies())
			}
		})
	}
}

func TestRefreshUsesCurrentRole(t *testing.T) {
	account := testAccount(t, true)
	account.Role = "viewer"
	rec := refresh(t, &fakeAccountRepo{account: account}, "refresh", "admin")

	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name != "access_token" {
			continue
		}
		claims, err := middleware.ParseAndValidateToken(cookie.Value, testJWTSecret)
		if err != nil {
			t.Fatal(err)
		}
		if claims.Role != "viewer" {
			t.Errorf("role = %q, want the role stored in the database", claims.Role)
		}
		return
	}
	t.Fatal("no access_token cookie")
}

func refresh(t *testing.T, repo *fakeAccountRepo, tokenType, role string) *httptest.ResponseRecorder {
	t.Helper()
	token, err := middleware.GenerateToken(testJWTSecret, time.Hour, "content-hub", role, tokenType, 7)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/refresh", nil)
	req.AddCookie(&http.Cookie{Name: "refresh_token", Value: token})
	rec := httptest.NewRecorder()
	newAccountEngine(t, repo).ServeHTTP(rec, req)
	return rec
}
