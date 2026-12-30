package http

import (
	"strconv"
	"time"

	"github.com/quoctann/content-hub/internal/domain"
)

type ContentResponse struct {
	ID        int64              `json:"id"`
	Title     *string            `json:"title"`
	TextData  *string            `json:"text_data"`
	OCRText   *string            `json:"ocr_text"`
	Caption   *string            `json:"caption"`
	Link      *string            `json:"link"`
	Type      domain.ContentType `json:"type"`
	Rank      float64            `json:"rank"`
	IsHidden  bool               `json:"is_hidden"`
	CreatedAt *time.Time         `json:"created_at"`
	UpdatedAt *time.Time         `json:"updated_at"`
}

func ToContentResponse(c *domain.Content) *ContentResponse {
	return &ContentResponse{
		ID:        c.ID,
		Title:     c.Title,
		TextData:  c.TextData,
		OCRText:   c.OCRText,
		Caption:   c.Caption,
		Link:      c.Link,
		Type:      c.Type,
		Rank:      c.Rank,
		IsHidden:  c.IsHidden,
		CreatedAt: c.CreatedAt,
		UpdatedAt: c.UpdatedAt,
	}
}

func ToContentResponseList(contents []domain.Content) []ContentResponse {
	responses := make([]ContentResponse, len(contents))
	for i := range contents {
		responses[i] = *ToContentResponse(&contents[i])
	}
	return responses
}

type PaginationMetaResponse struct {
	TotalCount int64  `json:"total_count"`
	PageSize   int64  `json:"page_size"`
	Cursor     string `json:"cursor"`
	NextCursor string `json:"next_cursor"`
	HasMore    bool   `json:"has_more"`
}

type ContentSearchResponseWrapper struct {
	Items      []ContentResponse      `json:"items"`
	Pagination PaginationMetaResponse `json:"pagination"`
}

// ToContentSearchResponse describes the page at offset. The next cursor is the
// offset of the following page, or empty on the last one.
func ToContentSearchResponse(page *domain.ContentPage, cursor string, offset, pageSize int64) *ContentSearchResponseWrapper {
	pagination := PaginationMetaResponse{
		TotalCount: page.TotalCount,
		PageSize:   pageSize,
		Cursor:     cursor,
	}
	if next := offset + pageSize; int64(len(page.Items)) == pageSize && next < page.TotalCount {
		pagination.HasMore = true
		pagination.NextCursor = strconv.FormatInt(next, 10)
	}
	return &ContentSearchResponseWrapper{Items: ToContentResponseList(page.Items), Pagination: pagination}
}

type AdminPaginationResponse struct {
	TotalCount int64 `json:"total_count"`
	Page       int64 `json:"page"`
	PageSize   int64 `json:"page_size"`
	TotalPages int64 `json:"total_pages"`
}

type AdminContentResponseWrapper struct {
	Items      []ContentResponse       `json:"items"`
	Pagination AdminPaginationResponse `json:"pagination"`
}

func ToAdminContentResponse(result *domain.ContentPage, page, pageSize int64) *AdminContentResponseWrapper {
	totalPages := max(1, (result.TotalCount+pageSize-1)/pageSize)
	return &AdminContentResponseWrapper{
		Items: ToContentResponseList(result.Items),
		Pagination: AdminPaginationResponse{
			TotalCount: result.TotalCount,
			Page:       page,
			PageSize:   pageSize,
			TotalPages: totalPages,
		},
	}
}
