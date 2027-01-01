package bootstrap

import (
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/quoctann/content-hub/pkg/config"
	"github.com/quoctann/content-hub/pkg/logger"
	"github.com/quoctann/content-hub/pkg/middleware"
	"github.com/quoctann/content-hub/pkg/server"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
)

const shutdownTimeout = 30 * time.Second

// Run starts the API and blocks until it fails or is told to stop.
func Run() error {
	deps, err := InitDependencies()
	if err != nil {
		return err
	}
	defer deps.Close()

	if err := RunMigrations(deps); err != nil {
		return err
	}

	engine := newEngine(deps.Config)
	SetupRouter(engine, deps)

	cfg := deps.Config.Server
	deps.Logger.Info("Starting server", slog.String("addr", ":"+cfg.Port))
	err = server.Run(&http.Server{
		Addr:           ":" + cfg.Port,
		Handler:        engine,
		ReadTimeout:    cfg.ReadTimeout,
		WriteTimeout:   cfg.WriteTimeout,
		MaxHeaderBytes: 1 << 20, // 1 MB
	}, shutdownTimeout)
	deps.Logger.Info("Shutting down server...")
	return err
}

// newEngine installs the middleware shared by every route. Order matters:
// request ID, client info and tracing come first so that access logs and
// recovered panics carry them.
func newEngine(cfg *config.Config) *gin.Engine {
	if cfg.Server.AppEnv == "prod" {
		gin.SetMode(gin.ReleaseMode)
	}

	accessLog := logger.NewAccess(cfg.Observability.OTelServiceName, cfg.Server.AppEnv, os.Stdout, os.Stderr)
	engine := gin.New()
	engine.Use(
		middleware.RequestIDMiddleware(),
		middleware.ClientInfoMiddleware(),
		otelgin.Middleware(cfg.Observability.OTelServiceName, otelgin.WithFilter(isTraced)),
		middleware.AccessLog(accessLog),
		middleware.Recovery(accessLog),
		middleware.CORSMiddleware(cfg),
		middleware.SecurityHeaders(middleware.CSPOptions{
			DefaultSrc: cfg.Security.CSPDefaultSrc,
			ScriptSrc:  cfg.Security.CSPScriptSrc,
			StyleSrc:   cfg.Security.CSPStyleSrc,
			ImgSrc:     cfg.Security.CSPImgSrc,
			FontSrc:    cfg.Security.CSPFontSrc,
			ConnectSrc: cfg.Security.CSPConnectSrc,
			FrameSrc:   cfg.Security.CSPFrameSrc,
			MediaSrc:   cfg.Security.CSPMediaSrc,
			ObjectSrc:  cfg.Security.CSPObjectSrc,
		}),
	)
	return engine
}

func isTraced(r *http.Request) bool {
	return r.URL.Path != "/health" && !strings.HasPrefix(r.URL.Path, "/health/")
}
