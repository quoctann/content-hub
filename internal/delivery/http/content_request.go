package http

import (
	"math"
	"strconv"
	"strings"

	"github.com/quoctann/content-hub/internal/domain"
)

type CreateContentRequest struct {
	Title    *string `json:"title"`
	TextData *string `json:"text_data"`
	OCRText  *string `json:"ocr_text"`
	Caption  *string `json:"caption"`
	Link     *string `json:"link"`
	Type     string  `json:"type" binding:"required,oneof=text image video"`
}

// UpdateContentRequest is a partial update: omitted fields are left unchanged
// and an explicit null clears a nullable text field. type and is_hidden are
// not nullable, so for them null is treated the same as omitted.
type UpdateContentRequest struct {
	Title    NullableString `json:"title" swaggertype:"string"`
	TextData NullableString `json:"text_data" swaggertype:"string"`
	OCRText  NullableString `json:"ocr_text" swaggertype:"string"`
	Caption  NullableString `json:"caption" swaggertype:"string"`
	Link     NullableString `json:"link" swaggertype:"string"`
	Type     *string        `json:"type" binding:"omitempty,oneof=text image video"`
	IsHidden *bool          `json:"is_hidden"`
}

func (r UpdateContentRequest) ToPatch() domain.ContentPatch {
	patch := domain.ContentPatch{
		Title:    r.Title.toDomain(),
		TextData: r.TextData.toDomain(),
		OCRText:  r.OCRText.toDomain(),
		Caption:  r.Caption.toDomain(),
		Link:     r.Link.toDomain(),
	}
	if r.Type != nil {
		patch.Type = domain.Some(domain.ContentType(*r.Type))
	}
	if r.IsHidden != nil {
		patch.IsHidden = domain.Some(*r.IsHidden)
	}
	return patch
}

type BulkDeleteRequest struct {
	IDs []int64 `json:"ids" binding:"required,min=1,dive,min=1"`
}

type ToggleHideRequest struct {
	Hidden *bool `json:"hidden" binding:"required"`
}

type contentIDRequest struct {
	ID int64 `uri:"id" binding:"required,min=1"`
}

// contentFilterRequest is the part of a search shared by the public and admin
// lists.
type contentFilterRequest struct {
	Keywords  string `form:"keywords"`
	MatchType string `form:"match_type" binding:"omitempty,oneof=and or"`
	Type      string `form:"type" binding:"omitempty,oneof=text image video"`
}

func (r contentFilterRequest) toFilter() domain.SearchFilter {
	return domain.SearchFilter{
		Keywords:    strings.FieldsFunc(r.Keywords, func(c rune) bool { return c == ',' }),
		MatchType:   r.MatchType,
		ContentType: domain.ContentType(r.Type),
	}
}

type SearchContentRequest struct {
	contentFilterRequest
	Num    int64  `form:"num" binding:"omitempty,min=1,max=100"`
	Cursor string `form:"cursor"`
}

// offset decodes the cursor, which is the offset of the page to read. An empty
// or invalid cursor starts from the beginning.
func (r SearchContentRequest) offset() int64 {
	offset, err := strconv.ParseInt(r.Cursor, 10, 64)
	if err != nil {
		return 0
	}
	return max(0, offset)
}

type AdminListContentRequest struct {
	contentFilterRequest
	Page     int64  `form:"page" binding:"omitempty,min=1"`
	PageSize int64  `form:"page_size" binding:"omitempty,min=1,max=100"`
	Visible  string `form:"visible" binding:"omitempty,oneof=true false"`
}

// offset reports false when the page number is too large to address.
func (r AdminListContentRequest) offset() (int64, bool) {
	if r.Page-1 > math.MaxInt64/r.PageSize {
		return 0, false
	}
	return (r.Page - 1) * r.PageSize, true
}

func (r AdminListContentRequest) toFilter() domain.SearchFilter {
	filter := r.contentFilterRequest.toFilter()
	filter.IncludeHidden = true
	filter.VisibilityFilter = r.Visible
	return filter
}

func (r CreateContentRequest) ToDomain() *domain.Content {
	return &domain.Content{
		Type:     domain.ContentType(r.Type),
		Title:    r.Title,
		TextData: r.TextData,
		OCRText:  r.OCRText,
		Caption:  r.Caption,
		Link:     r.Link,
	}
}
