package http

import (
	"cmp"
	"github.com/gin-gonic/gin"
	"net/http"

	"github.com/quoctann/content-hub/internal/domain"
	"github.com/quoctann/content-hub/pkg/logger"
)

type ContentHandler struct {
	CUsecase domain.ContentUsecase
	Logger   logger.ILogger
}

// NewContentHandler registers the public, read-only content routes.
// Writes are only exposed through NewAdminContentHandler (JWT + CSRF).
func NewContentHandler(r gin.IRouter, us domain.ContentUsecase, l logger.ILogger) {
	handler := &ContentHandler{
		CUsecase: us,
		Logger:   l,
	}
	r.GET("/contents", handler.Search)
}

func NewAdminContentHandler(r gin.IRouter, us domain.ContentUsecase, l logger.ILogger) {
	handler := &ContentHandler{
		CUsecase: us,
		Logger:   l,
	}

	r.POST("", handler.Store)
	r.PUT("/:id", handler.Update)
	r.GET("", handler.AdminList)
	r.GET("/:id", handler.GetByID)
	r.DELETE("/:id", handler.Delete)
	r.DELETE("/bulk-delete", handler.BulkDelete)
	r.PATCH("/:id/hide", handler.ToggleHide)
}

// Search godoc
// @Summary      Search contents
// @Description  Search contents by keywords and type
// @Tags         contents
// @Accept       json
// @Produce      json
// @Param        keywords   query     string  false  "Comma-separated keywords: hello,world"
// @Param        match_type query     string  false  "Match type: and (all must match) or or (any match), default or"
// @Param        type       query     string  false  "Content type filter (image, text, video)"
// @Param        num        query     int     false  "Number of results"
// @Param        cursor     query     string  false  "Cursor for pagination"
// @Success      200        {object}  ContentSearchResponseWrapper
// @Failure      400        {object}  map[string]string
// @Failure      500        {object}  map[string]string
// @Router       /contents [get]
func (h *ContentHandler) Search(c *gin.Context) {
	var req SearchContentRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		respondInvalidRequest(c)
		return
	}
	req.Num = cmp.Or(req.Num, 10)

	offset := req.offset()
	page, err := h.CUsecase.Search(c.Request.Context(), req.toFilter(), offset, req.Num)
	if err != nil {
		respondFailure(c, h.Logger, err, "failed to search contents")
		return
	}

	c.JSON(http.StatusOK, ToContentSearchResponse(page, req.Cursor, offset, req.Num))
}

// Store godoc
// @Summary      Store content
// @Description  Store a new content
// @Tags         admin-contents
// @Accept       json
// @Produce      json
// @Param        content  body      CreateContentRequest  true  "Content"
// @Success      201      {object}  ContentResponse
// @Failure      400      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Security     CSRFToken
// @Router       /admin/contents [post]
func (h *ContentHandler) Store(c *gin.Context) {
	var req CreateContentRequest
	if err := c.ShouldBind(&req); err != nil {
		respondInvalidRequest(c)
		return
	}
	content := req.ToDomain()

	if err := h.CUsecase.Create(c.Request.Context(), content); err != nil {
		respondFailure(c, h.Logger, err, "failed to store content")
		return
	}

	c.JSON(http.StatusCreated, ToContentResponse(content))
}

// Update godoc
// @Summary      Update content
// @Description  Update existing content (supports partial updates)
// @Tags         admin-contents
// @Accept       json
// @Produce      json
// @Param        id       path      int                      true  "Content ID"
// @Param        content  body      UpdateContentRequest  true  "Content (partial fields allowed)"
// @Success      200      {object}  ContentResponse
// @Failure      400      {object}  map[string]string
// @Failure      404      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Security     CSRFToken
// @Router       /admin/contents/{id} [put]
func (h *ContentHandler) Update(c *gin.Context) {
	var path contentIDRequest
	if err := c.ShouldBindUri(&path); err != nil {
		respondInvalidRequest(c)
		return
	}

	var req UpdateContentRequest
	if err := c.ShouldBind(&req); err != nil {
		respondInvalidRequest(c)
		return
	}

	updated, err := h.CUsecase.Update(c.Request.Context(), path.ID, req.ToPatch())
	if err != nil {
		respondFailure(c, h.Logger, err, "failed to update content")
		return
	}

	c.JSON(http.StatusOK, ToContentResponse(updated))
}

// AdminList godoc
// @Summary      List all content for admin
// @Description  List all content including hidden ones, with optional search/filter
// @Tags         admin-contents
// @Accept      json
// @Produce    json
// @Param       page      query  int     false  "Page number (1-based)"
// @Param       page_size query  int     false  "Items per page (default 20, max 100)"
// @Param       keywords  query  string  false  "Comma-separated keywords: hello,world"
// @Param       type      query  string  false  "Content type filter (image, text, video)"
// @Param       visible   query  string  false  "Visibility filter: true (visible only), false (hidden only), or empty (all)"
// @Success    200      {object}  AdminContentResponseWrapper
// @Failure    500      {object}  map[string]string
// @Security   CSRFToken
// @Router    /admin/contents [get]
func (h *ContentHandler) AdminList(c *gin.Context) {
	var req AdminListContentRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		respondInvalidRequest(c)
		return
	}
	req.Page = cmp.Or(req.Page, 1)
	req.PageSize = cmp.Or(req.PageSize, 20)

	offset, ok := req.offset()
	if !ok {
		respondInvalidRequest(c)
		return
	}

	page, err := h.CUsecase.Search(c.Request.Context(), req.toFilter(), offset, req.PageSize)
	if err != nil {
		respondFailure(c, h.Logger, err, "failed to list contents")
		return
	}

	c.JSON(http.StatusOK, ToAdminContentResponse(page, req.Page, req.PageSize))
}

// GetByID godoc
// @Summary      Get content by ID
// @Description  Get a single content entry by its ID
// @Tags         admin-contents
// @Accept       json
// @Produce      json
// @Param        id      path      int  true  "Content ID"
// @Success      200     {object}  ContentResponse
// @Failure      400     {object}  map[string]string
// @Failure      404     {object}  map[string]string
// @Failure      500     {object}  map[string]string
// @Security     CSRFToken
// @Router       /admin/contents/{id} [get]
func (h *ContentHandler) GetByID(c *gin.Context) {
	var path contentIDRequest
	if err := c.ShouldBindUri(&path); err != nil {
		respondInvalidRequest(c)
		return
	}

	content, err := h.CUsecase.GetByID(c.Request.Context(), path.ID)
	if err != nil {
		respondFailure(c, h.Logger, err, "failed to get content")
		return
	}

	c.JSON(http.StatusOK, ToContentResponse(content))
}

// Delete godoc
// @Summary      Delete content
// @Description  Soft-delete a content entry
// @Tags         admin-contents
// @Accept       json
// @Produce      json
// @Param        id      path      int  true  "Content ID"
// @Success      204     "No Content"
// @Failure      400     {object}  map[string]string
// @Failure      404     {object}  map[string]string
// @Failure      500     {object}  map[string]string
// @Security     CSRFToken
// @Router       /admin/contents/{id} [delete]
func (h *ContentHandler) Delete(c *gin.Context) {
	var path contentIDRequest
	if err := c.ShouldBindUri(&path); err != nil {
		respondInvalidRequest(c)
		return
	}

	if err := h.CUsecase.Delete(c.Request.Context(), path.ID); err != nil {
		respondFailure(c, h.Logger, err, "failed to delete content")
		return
	}

	c.Status(http.StatusNoContent)
}

// ToggleHide godoc
// @Summary      Toggle content visibility
// @Description  Set content as hidden or visible
// @Tags         admin-contents
// @Accept       json
// @Produce      json
// @Param        id       path      int                true  "Content ID"
// @Param        request  body      ToggleHideRequest  true  "Hidden state"
// @Success      200      {object}  ContentResponse
// @Failure      400      {object}  map[string]string
// @Failure      404      {object}  map[string]string
// @Failure      500     {object}  map[string]string
// @Security     CSRFToken
// @Router       /admin/contents/{id}/hide [patch]
func (h *ContentHandler) ToggleHide(c *gin.Context) {
	var path contentIDRequest
	if err := c.ShouldBindUri(&path); err != nil {
		respondInvalidRequest(c)
		return
	}

	var req ToggleHideRequest
	if err := c.ShouldBind(&req); err != nil {
		respondInvalidRequest(c)
		return
	}

	if err := h.CUsecase.SetHidden(c.Request.Context(), path.ID, *req.Hidden); err != nil {
		respondFailure(c, h.Logger, err, "failed to toggle hide")
		return
	}

	content, err := h.CUsecase.GetByID(c.Request.Context(), path.ID)
	if err != nil {
		respondFailure(c, h.Logger, err, "failed to get content after toggle")
		return
	}

	c.JSON(http.StatusOK, ToContentResponse(content))
}

func (h *ContentHandler) BulkDelete(c *gin.Context) {
	var req BulkDeleteRequest
	if err := c.ShouldBind(&req); err != nil {
		respondInvalidRequest(c)
		return
	}

	if err := h.CUsecase.DeleteMany(c.Request.Context(), req.IDs); err != nil {
		respondFailure(c, h.Logger, err, "failed to bulk delete contents")
		return
	}

	c.Status(http.StatusNoContent)
}
