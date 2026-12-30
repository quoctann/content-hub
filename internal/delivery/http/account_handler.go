package http

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/quoctann/content-hub/internal/domain"
	"github.com/quoctann/content-hub/pkg/logger"
	"github.com/quoctann/content-hub/pkg/middleware"
	"github.com/quoctann/content-hub/pkg/server"
)

const (
	refreshTokenCookie = "refresh_token"
	csrfTokenCookie    = "csrf_token"
)

type AccountHandler struct {
	usecase domain.AccountUsecase
	// secureCookies limits cookies to HTTPS; off only for local development.
	secureCookies bool
	logger        logger.ILogger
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
func NewAccountHandler(r, loginGroup server.RouterGroup, au domain.AccountUsecase, secureCookies bool, l logger.ILogger) {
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
func (h *AccountHandler) Login(c server.Context) {
	var req LoginRequest
	if err := c.Bind(&req); err != nil {
		respondInvalidRequest(c)
		return
	}

	session, err := h.usecase.Login(c.Request().Context(), req.Username, req.Password)
	if errors.Is(err, domain.ErrUnauthorized) {
		h.logger.Warn(c.Request().Context(), "failed login attempt", logger.String("username", req.Username), logger.Error(err))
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
func (h *AccountHandler) Refresh(c server.Context) {
	refreshToken, err := c.Cookie(refreshTokenCookie)
	if err != nil || refreshToken == "" {
		respondError(c, http.StatusUnauthorized, "missing refresh token")
		return
	}

	session, err := h.usecase.Refresh(c.Request().Context(), refreshToken)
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
func (h *AccountHandler) Logout(c server.Context) {
	h.setCookie(c, middleware.AccessTokenCookie, "", -1)
	h.setCookie(c, refreshTokenCookie, "", -1)
	h.setCookie(c, csrfTokenCookie, "", -1)

	c.JSON(http.StatusOK, map[string]string{"message": "logged out"})
}

// startSession stores the session in cookies and returns a new CSRF token for
// the client to send back in the X-CSRF-Token header.
func (h *AccountHandler) startSession(c server.Context, session *domain.Session) (string, error) {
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
func (h *AccountHandler) setCookie(c server.Context, name, value string, maxAge int) {
	c.SetCookie(name, value, maxAge, "/", h.secureCookies, name != csrfTokenCookie)
}

func generateCSRFToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
