package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/quoctann/content-hub/internal/domain"
	"github.com/quoctann/content-hub/pkg/logger"
)

func respondError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"error": message})
}

func respondInvalidRequest(c *gin.Context) {
	respondError(c, http.StatusBadRequest, "invalid request")
}

// respondFailure maps a usecase error to a response: 400 for a broken content
// rule, 404 only for a missing row, and a logged 500 for everything else, so a
// database outage is never reported as "not found".
func respondFailure(c *gin.Context, l *slog.Logger, err error, msg string) {
	var invalid *domain.ValidationError
	switch {
	case errors.As(err, &invalid):
		respondError(c, http.StatusBadRequest, invalid.Message)
	case errors.Is(err, domain.ErrNotFound):
		respondError(c, http.StatusNotFound, "content not found")
	default:
		l.ErrorContext(c.Request.Context(), msg, logger.Err(err))
		respondError(c, http.StatusInternalServerError, "internal server error")
	}
}
