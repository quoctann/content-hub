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
	"github.com/quoctann/content-hub/pkg/logger"
	"github.com/quoctann/content-hub/pkg/server"
	"github.com/quoctann/content-hub/pkg/token"
)

var testTokens = token.NewManager("test-only-secret-at-least-32-characters")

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
	engine := gin.New()
	r := server.NewGinRouter(engine).Group("/")
	NewAccountHandler(r, r, usecase.NewAccountUsecase(repo, testTokens, time.Hour), true, testLogger(t))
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
			req := httptest.NewRequest(http.MethodPost, "/account/login", strings.NewReader(`{"username":"u","password":"`+tt.password+`"}`))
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
		tokenType token.Kind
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
		claims, err := testTokens.Verify(token.Access, cookie.Value)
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

func refresh(t *testing.T, repo *fakeAccountRepo, kind token.Kind, role string) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := testTokens.Issue(kind, token.Claims{AccountID: 7, Role: role}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/account/refresh", nil)
	req.AddCookie(&http.Cookie{Name: "refresh_token", Value: raw})
	rec := httptest.NewRecorder()
	newAccountEngine(t, repo).ServeHTTP(rec, req)
	return rec
}

func TestLoginSetsSessionCookies(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/account/login", strings.NewReader(`{"username":"u","password":"right"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	newAccountEngine(t, &fakeAccountRepo{account: testAccount(t, true)}).ServeHTTP(rec, req)

	wantMaxAge := map[string]int{"access_token": 3600, "refresh_token": 7 * 3600, "csrf_token": 3600}
	for _, cookie := range rec.Result().Cookies() {
		if cookie.MaxAge != wantMaxAge[cookie.Name] {
			t.Errorf("%s max age = %d, want %d", cookie.Name, cookie.MaxAge, wantMaxAge[cookie.Name])
		}
		if readable := cookie.Name == "csrf_token"; cookie.HttpOnly == readable || !cookie.Secure || cookie.Path != "/" {
			t.Errorf("unexpected attributes: %+v", cookie)
		}
		delete(wantMaxAge, cookie.Name)
	}
	if len(wantMaxAge) != 0 {
		t.Errorf("missing cookies: %v", wantMaxAge)
	}
}
