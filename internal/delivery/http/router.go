package http

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/quoctann/content-hub/docs"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func RegisterHealthChecks(r gin.IRouter) {
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
		})
	})
	r.HEAD("/health", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	// Swagger only available in non-production environments
	if gin.Mode() != gin.ReleaseMode {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}
}

// RegisterK8SHealthChecks sets up Kubernetes-compatible health check endpoints
// @Summary Liveness probe
// @Description Returns 200 if the application is running
// @Tags health
// @Produce json
// @Success 200 {object} map[string]string
// @Router /health/live [get]
func RegisterK8SHealthChecks(r gin.IRouter, dbPool *pgxpool.Pool) {
	health := r.Group("/health")
	{
		// Liveness probe - checks if the application is running
		health.GET("/live", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{
				"status": "alive",
			})
		})

		// Readiness probe - checks if the application is ready to serve traffic
		// @Summary Readiness probe
		// @Description Returns 200 if the application is ready to serve traffic (database is accessible)
		// @Tags health
		// @Produce json
		// @Success 200 {object} map[string]string
		// @Failure 503 {object} map[string]string
		// @Router /health/ready [get]
		health.GET("/ready", func(c *gin.Context) {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
			defer cancel()

			// Check database connectivity
			if err := dbPool.Ping(ctx); err != nil {
				c.JSON(http.StatusServiceUnavailable, gin.H{
					"status": "not ready",
					"error":  "database connection failed",
				})
				return
			}

			c.JSON(http.StatusOK, gin.H{
				"status": "ready",
			})
		})
	}
}
