package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/quoctann/content-hub/cmd/shared"
	"github.com/quoctann/content-hub/internal/domain"
	"github.com/quoctann/content-hub/internal/storage"
	"github.com/quoctann/content-hub/pkg/config"
	"github.com/quoctann/content-hub/pkg/database"
	"github.com/quoctann/content-hub/pkg/logger"
	"github.com/quoctann/content-hub/pkg/observability"
)

type Dependencies struct {
	Logger     *slog.Logger
	Config     *config.Config
	DBPool     *pgxpool.Pool
	MediaStore domain.MediaStore

	shutdownTracing observability.Shutdown
	closeOnce       sync.Once
}

func InitDependencies() (*Dependencies, error) {
	cfg, err := shared.LoadConfig()
	if err != nil {
		return nil, err
	}

	l := logger.New(cfg.Logger.Level, os.Stdout, os.Stderr)

	shutdownTracing, err := observability.InitTracing(context.Background(), observability.TracingConfig{
		Disabled:    cfg.Observability.OTelSDKDisabled,
		Endpoint:    cfg.Observability.OTelExporterOTLPEndpoint,
		Insecure:    cfg.Observability.OTelExporterOTLPInsecure,
		ServiceName: cfg.Observability.OTelServiceName,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to initialize tracing: %w", err)
	}

	dbPool, err := database.NewPostgresConnection(cfg, l)
	if err != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdownTracing(shutdownCtx)
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	var mediaStore domain.MediaStore
	if cfg.Upload.Enabled {
		mediaStore = storage.NewImageKitStore(cfg.Upload.ImageKitEndpoint, cfg.Upload.ImageKitPrivateKey, cfg.Upload.ImageKitFolder, cfg.Upload.Timeout)
	}

	return &Dependencies{
		Logger:          l,
		Config:          cfg,
		DBPool:          dbPool,
		MediaStore:      mediaStore,
		shutdownTracing: shutdownTracing,
	}, nil
}

// Close releases application dependencies. It is safe to call more than once.
func (d *Dependencies) Close() {
	d.closeOnce.Do(func() {
		if d.DBPool != nil {
			d.DBPool.Close()
		}

		if d.shutdownTracing != nil {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if err := d.shutdownTracing(shutdownCtx); err != nil && d.Logger != nil {
				d.Logger.Error("Failed to shutdown tracing", logger.Err(err))
			}
			cancel()
		}

		if d.Logger != nil {
			d.Logger.Info("Server exited gracefully")
		}
	})
}
