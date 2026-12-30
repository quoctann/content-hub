package http

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/quoctann/content-hub/internal/domain"
	"github.com/quoctann/content-hub/pkg/logger"
	"github.com/quoctann/content-hub/pkg/middleware"
)

const (
	refreshTokenCookie = "refresh_token"
	csrfTokenCookie    = "csrf_token"
)

type AccountHandler struct {
	usecase domain.AccountUsecase
	// secureCookies limits cookies to HTTPS; off only for local development.
	secureCookies bool
	logger        *slog.Logger
}

type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type LoginResponse struct {
	CSRFToken string `json:"csrf_token"`
	ExpiresIn int64  `json:"expires_in"`
}

type RefreshResponse struct {
	CSRFToken string `json:"csrf_token"`
	ExpiresIn int64  `json:"expires_in"`
}

// NewAccountHandler registers the account routes. Only login goes on the
// loginGroup, whose rate limit guards against password guessing; refresh and
// logout must keep working when that limit is used up.
func NewAccountHandler(r, loginGroup gin.IRouter, au domain.AccountUsecase, secureCookies bool, l *slog.Logger) {
	handler := &AccountHandler{usecase: au, secureCookies: secureCookies, logger: l}
	loginGroup.POST("/account/login", handler.Login)
	r.POST("/account/refresh", handler.Refresh)
	r.POST("/account/logout", handler.Logout)
}

// Login godoc
// @Summary      Login
// @Description  Authenticate with username and password, returns access/refresh tokens in cookies
// @Tags         account
// @Accept       json
// @Produce      json
// @Param        request  body      LoginRequest    true  "Login credentials"
// @Success      200      {object}  LoginResponse
// @Failure      400      {object}  map[string]string
// @Failure      401      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /account/login [post]
func (h *AccountHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBind(&req); err != nil {
		respondInvalidRequest(c)
		return
	}

	session, err := h.usecase.Login(c.Request.Context(), req.Username, req.Password)
	if errors.Is(err, domain.ErrUnauthorized) {
		h.logger.WarnContext(c.Request.Context(), "failed login attempt", slog.String("username", req.Username), logger.Err(err))
		respondError(c, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if err != nil {
		respondFailure(c, h.logger, err, "failed to log in")
		return
	}

	csrfToken, err := h.startSession(c, session)
	if err != nil {
		respondFailure(c, h.logger, err, "failed to start session")
		return
	}
	c.JSON(http.StatusOK, LoginResponse{CSRFToken: csrfToken, ExpiresIn: int64(session.AccessTTL.Seconds())})
}

// Refresh godoc
// @Summary      Refresh token
// @Description  Refresh access token using refresh token from cookie
// @Tags         account
// @Accept       json
// @Produce      json
// @Success      200      {object}  RefreshResponse
// @Failure      401      {object}  map[string]string
// @Failure      500      {object}  map[string]string
// @Router       /account/refresh [post]
func (h *AccountHandler) Refresh(c *gin.Context) {
	refreshToken, err := c.Cookie(refreshTokenCookie)
	if err != nil || refreshToken == "" {
		respondError(c, http.StatusUnauthorized, "missing refresh token")
		return
	}

	session, err := h.usecase.Refresh(c.Request.Context(), refreshToken)
	if errors.Is(err, domain.ErrUnauthorized) {
		respondError(c, http.StatusUnauthorized, "invalid refresh token")
		return
	}
	if err != nil {
		respondFailure(c, h.logger, err, "failed to refresh session")
		return
	}

	csrfToken, err := h.startSession(c, session)
	if err != nil {
		respondFailure(c, h.logger, err, "failed to start session")
		return
	}
	c.JSON(http.StatusOK, RefreshResponse{CSRFToken: csrfToken, ExpiresIn: int64(session.AccessTTL.Seconds())})
}

// Logout godoc
// @Summary      Logout
// @Description  Clear access/refresh tokens cookies
// @Tags         account
// @Accept       json
// @Produce      json
// @Success      200  {object}  map[string]string
// @Router       /account/logout [post]
func (h *AccountHandler) Logout(c *gin.Context) {
	h.setCookie(c, middleware.AccessTokenCookie, "", -1)
	h.setCookie(c, refreshTokenCookie, "", -1)
	h.setCookie(c, csrfTokenCookie, "", -1)

	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}

// startSession stores the session in cookies and returns a new CSRF token for
// the client to send back in the X-CSRF-Token header.
func (h *AccountHandler) startSession(c *gin.Context, session *domain.Session) (string, error) {
	csrfToken, err := generateCSRFToken()
	if err != nil {
		return "", err
	}
	h.setCookie(c, middleware.AccessTokenCookie, session.AccessToken, int(session.AccessTTL.Seconds()))
	h.setCookie(c, csrfTokenCookie, csrfToken, int(session.AccessTTL.Seconds()))
	if session.RefreshToken != "" {
		h.setCookie(c, refreshTokenCookie, session.RefreshToken, int(session.RefreshTTL.Seconds()))
	}
	return csrfToken, nil
}

// setCookie hides every cookie from JavaScript except the CSRF token, which the
// client has to read. A negative maxAge deletes the cookie.
func (h *AccountHandler) setCookie(c *gin.Context, name, value string, maxAge int) {
	c.SetCookie(name, value, maxAge, "/", "", h.secureCookies, name != csrfTokenCookie)
}

func generateCSRFToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
