package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/quoctann/content-hub/internal/domain"
	"github.com/quoctann/content-hub/internal/usecase"
	"github.com/quoctann/content-hub/pkg/server"
)

// fakeContentRepo holds one row and records whether it was written.
type fakeContentRepo struct {
	domain.ContentRepository
	current domain.Content
	written bool
}

func (r *fakeContentRepo) Create(context.Context, *domain.Content) error {
	r.written = true
	return nil
}

func (r *fakeContentRepo) GetByID(context.Context, int64) (*domain.Content, error) {
	c := r.current
	return &c, nil
}

func (r *fakeContentRepo) Update(context.Context, int64, domain.ContentPatch) (*domain.Content, error) {
	r.written = true
	return &r.current, nil
}

func TestContentValidation(t *testing.T) {
	body := "hello"
	textRow := domain.Content{ID: 1, Type: domain.Text, TextData: &body}
	imageRow := domain.Content{ID: 1, Type: domain.Image}

	tests := []struct {
		name    string
		method  string
		current domain.Content
		body    string
		want    int
	}{
		{"create text", http.MethodPost, textRow, `{"type":"text","text_data":"x"}`, http.StatusCreated},
		{"create empty text", http.MethodPost, textRow, `{"type":"text","text_data":"  "}`, http.StatusBadRequest},
		{"create text without body", http.MethodPost, textRow, `{"type":"text"}`, http.StatusBadRequest},
		{"create https link", http.MethodPost, textRow, `{"type":"image","link":"https://x/y.png"}`, http.StatusCreated},
		{"create javascript link", http.MethodPost, textRow, `{"type":"image","link":"javascript:alert(1)"}`, http.StatusBadRequest},
		{"create link without host", http.MethodPost, textRow, `{"type":"image","link":"https:///y.png"}`, http.StatusBadRequest},
		{"update title only", http.MethodPut, textRow, `{"title":"x"}`, http.StatusOK},
		{"update bad link", http.MethodPut, imageRow, `{"link":"data:text/html,x"}`, http.StatusBadRequest},
		{"clear link", http.MethodPut, imageRow, `{"link":null}`, http.StatusOK},
		{"clear body of text", http.MethodPut, textRow, `{"text_data":null}`, http.StatusBadRequest},
		{"clear body of image", http.MethodPut, imageRow, `{"text_data":null}`, http.StatusOK},
		{"empty image to text", http.MethodPut, imageRow, `{"type":"text"}`, http.StatusBadRequest},
		{"image to text with body", http.MethodPut, imageRow, `{"type":"text","text_data":"x"}`, http.StatusOK},
		{"text to image clearing body", http.MethodPut, textRow, `{"type":"image","text_data":null}`, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			repo := &fakeContentRepo{current: tt.current}
			engine := gin.New()
			group := server.NewGinRouter(engine).Group("/contents")
			NewAdminContentHandler(group, usecase.NewContentUsecase(repo, time.Second), testLogger(t))

			path := "/contents"
			if tt.method == http.MethodPut {
				path += "/1"
			}
			req := httptest.NewRequest(tt.method, path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)

			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d (%s)", rec.Code, tt.want, rec.Body)
			}
			if ok := tt.want < http.StatusBadRequest; repo.written != ok {
				t.Errorf("written = %v, want %v", repo.written, ok)
			}
		})
	}
}
