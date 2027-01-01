package bootstrap

import (
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	httpDelivery "github.com/quoctann/content-hub/internal/delivery/http"
	"github.com/quoctann/content-hub/internal/repository/postgres"
	"github.com/quoctann/content-hub/internal/usecase"
	"github.com/quoctann/content-hub/pkg/middleware"
	"github.com/quoctann/content-hub/pkg/token"
)

// SetupRouter wires handlers, usecases and repositories to their routes.
func SetupRouter(router gin.IRouter, deps *Dependencies) {
	httpDelivery.RegisterHealthChecks(router)
	httpDelivery.RegisterK8SHealthChecks(router, deps.DBPool)

	// Setup Content module
	contentRepo := postgres.NewContentRepo(deps.DBPool)
	contentUsecase := usecase.NewContentUsecase(contentRepo, 5*time.Second)

	// Setup Account module
	tokens := token.NewManager(deps.Config.Security.JWTSecret)
	accountRepo := postgres.NewAccountRepo(deps.DBPool)
	accountUsecase := usecase.NewAccountUsecase(accountRepo, tokens, deps.Config.Security.JWTExpiry)

	// Public account routes. Only login is rate limited: 5 attempts per minute per IP
	loginGroup := router.Group("/")
	loginGroup.Use(middleware.RateLimiter(rate.Every(time.Minute/5), 5))
	httpDelivery.NewAccountHandler(router.Group("/"), loginGroup, accountUsecase, deps.Config.Server.AppEnv != "local", deps.Logger)

	// Public, read-only content routes (search only; writes live under /admin)
	contentGroup := router.Group("/")
	httpDelivery.NewContentHandler(contentGroup, contentUsecase, deps.Logger)

	// Protected routes (JWT auth + CSRF)
	adminGroup := router.Group("/admin")
	adminGroup.Use(middleware.RequireAdmin(tokens))
	adminGroup.Use(middleware.CSRFProtection())
	httpDelivery.NewAdminContentHandler(adminGroup.Group("/contents"), contentUsecase, deps.Logger)

	mediaGroup := adminGroup.Group("/media")
	// Burst covers one full batch plus the GET /limits call the upload dialog
	// makes first; before the limiter keyed on the real client IP it never fired.
	mediaGroup.Use(middleware.RateLimiter(rate.Every(time.Minute/12), deps.Config.Upload.MaxBatchFiles+1))
	httpDelivery.NewUploadHandler(mediaGroup, deps.MediaStore, deps.Config.Upload, deps.Logger)
}
