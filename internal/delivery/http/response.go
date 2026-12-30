package http

import (
	"errors"
	"net/http"

	"github.com/quoctann/content-hub/internal/domain"
	"github.com/quoctann/content-hub/pkg/logger"
	"github.com/quoctann/content-hub/pkg/server"
)

func respondError(c server.Context, status int, message string) {
	c.JSON(status, map[string]string{"error": message})
}

func respondInvalidRequest(c server.Context) {
	respondError(c, http.StatusBadRequest, "invalid request")
}

// respondFailure maps a usecase error to a response: 400 for a broken content
// rule, 404 only for a missing row, and a logged 500 for everything else, so a
// database outage is never reported as "not found".
func respondFailure(c server.Context, l logger.ILogger, err error, msg string) {
	var invalid *domain.ValidationError
	switch {
	case errors.As(err, &invalid):
		respondError(c, http.StatusBadRequest, invalid.Message)
	case errors.Is(err, domain.ErrNotFound):
		respondError(c, http.StatusNotFound, "content not found")
	default:
		l.Error(c.Request().Context(), msg, logger.Error(err))
		respondError(c, http.StatusInternalServerError, "internal server error")
	}
}
