package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/quoctann/content-hub/internal/domain"
	"github.com/quoctann/content-hub/internal/usecase"
	"github.com/quoctann/content-hub/pkg/server"
)

// fakeSearchRepo serves pages of a list with total rows and records the call.
type fakeSearchRepo struct {
	domain.ContentRepository
	total         int64
	filter        domain.SearchFilter
	offset, limit int64
}

func (r *fakeSearchRepo) Search(_ context.Context, filter domain.SearchFilter, offset, limit int64) (*domain.ContentPage, error) {
	r.filter, r.offset, r.limit = filter, offset, limit
	n := max(0, min(limit, r.total-offset))
	return &domain.ContentPage{Items: make([]domain.Content, n), TotalCount: r.total}, nil
}

func getContents(t *testing.T, repo *fakeSearchRepo, path string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	r := server.NewGinRouter(engine)
	u := usecase.NewContentUsecase(repo, time.Second)
	NewContentHandler(r.Group("/"), u, testLogger(t))
	NewAdminContentHandler(r.Group("/admin/contents"), u, testLogger(t))
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestPublicPagination(t *testing.T) {
	tests := []struct{ query, want string }{
		{"", `"pagination":{"total_count":25,"page_size":10,"cursor":"","next_cursor":"10","has_more":true}`},
		{"?cursor=10", `"pagination":{"total_count":25,"page_size":10,"cursor":"10","next_cursor":"20","has_more":true}`},
		{"?cursor=20", `"pagination":{"total_count":25,"page_size":10,"cursor":"20","next_cursor":"","has_more":false}`},
		{"?cursor=20&num=5", `"pagination":{"total_count":25,"page_size":5,"cursor":"20","next_cursor":"","has_more":false}`},
		{"?cursor=x&num=0", `"page_size":10,"cursor":"x","next_cursor":"10","has_more":true`},
		{"?cursor=-5", `"cursor":"-5","next_cursor":"10","has_more":true`},
		{"?num=101", `"error":"invalid request"`},
		{"?type=audio", `"error":"invalid request"`},
	}
	for _, tt := range tests {
		if body := getContents(t, &fakeSearchRepo{total: 25}, "/contents"+tt.query).Body.String(); !strings.Contains(body, tt.want) {
			t.Errorf("GET /contents%s = %s, want it to contain %s", tt.query, body, tt.want)
		}
	}
}

func TestAdminPagination(t *testing.T) {
	tests := []struct {
		query         string
		offset, limit int64
		want          string
	}{
		{"", 0, 20, `"pagination":{"total_count":25,"page":1,"page_size":20,"total_pages":2}`},
		{"?page=3&page_size=10", 20, 10, `"pagination":{"total_count":25,"page":3,"page_size":10,"total_pages":3}`},
		{"?page=9223372036854775807&page_size=100", 0, 0, `"error":"invalid request"`},
	}
	for _, tt := range tests {
		repo := &fakeSearchRepo{total: 25}
		if body := getContents(t, repo, "/admin/contents"+tt.query).Body.String(); !strings.Contains(body, tt.want) {
			t.Errorf("GET /admin/contents%s = %s, want it to contain %s", tt.query, body, tt.want)
		}
		if repo.offset != tt.offset || repo.limit != tt.limit {
			t.Errorf("GET /admin/contents%s read offset %d limit %d, want %d and %d", tt.query, repo.offset, repo.limit, tt.offset, tt.limit)
		}
	}
}

func TestSearchFilters(t *testing.T) {
	tests := []struct {
		path string
		want domain.SearchFilter
	}{
		{"/contents?keywords=a,b&type=image", domain.SearchFilter{Keywords: []string{"a", "b"}, ContentType: domain.Image}},
		{"/contents?keywords=a,,b&match_type=and", domain.SearchFilter{Keywords: []string{"a", "b"}, MatchType: "and"}},
		{"/contents?visible=false", domain.SearchFilter{}},
		{"/admin/contents?visible=false", domain.SearchFilter{IncludeHidden: true, VisibilityFilter: "false"}},
	}
	for _, tt := range tests {
		repo := &fakeSearchRepo{}
		getContents(t, repo, tt.path)
		if len(repo.filter.Keywords) == 0 {
			repo.filter.Keywords = nil
		}
		if !reflect.DeepEqual(repo.filter, tt.want) {
			t.Errorf("%s filter = %+v, want %+v", tt.path, repo.filter, tt.want)
		}
	}
}
