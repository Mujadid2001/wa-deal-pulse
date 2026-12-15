package httpx

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Mujadid2001/wa-deal-pulse/internal/config"
	"github.com/gin-gonic/gin"
)

type HTTPX struct {
	engine *gin.Engine
	logger *slog.Logger
}

type WebhookHandler interface {
	Get(c *gin.Context)
	Post(c *gin.Context)
}

func NewRouter(cfg config.Config, logger *slog.Logger, webhooks ...WebhookHandler) *gin.Engine {
	return NewRouterWithReadiness(cfg, logger, ReadinessChecks{}, webhooks...)
}

func NewRouterWithReadiness(
	cfg config.Config,
	logger *slog.Logger,
	readiness ReadinessChecks,
	webhooks ...WebhookHandler,
) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()

	engine.Use(requestIDMiddleware())
	engine.Use(accessLogMiddleware(logger))
	engine.Use(panicRecoveryMiddleware(logger))

	engine.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	engine.GET("/version", versionHandler)
	engine.GET("/readyz", readyHandler(readiness))

	if len(webhooks) > 0 && webhooks[0] != nil {
		limiter := newWebhookRateLimiter(webhookRateLimit, webhookRateWindow, nil)
		limited := webhookRateLimitMiddleware(limiter)
		engine.GET("/webhooks/whatsapp/:token", limited, webhooks[0].Get)
		engine.POST("/webhooks/whatsapp/:token", limited, webhooks[0].Post)
	}

	return engine
}

func MountAdmin(engine *gin.Engine, handler http.Handler) {
	engine.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path
		if path == "/admin" || strings.HasPrefix(path, "/admin/") {
			handler.ServeHTTP(c.Writer, c.Request)
			return
		}
		c.Status(http.StatusNotFound)
	})
}

func requestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = generateRequestID()
		}
		c.Set("request_id", requestID)
		c.Next()
	}
}

func generateRequestID() string {
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), time.Now().UnixNano())
}

func accessLogMiddleware(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		path := c.FullPath()
		if path == "" {
			path = "<unmatched>"
		}
		status := c.Writer.Status()
		duration := time.Since(start)
		var requestIDStr string
		if reqID, ok := c.Get("request_id"); ok {
			if idStr, ok := reqID.(string); ok {
				requestIDStr = idStr
			}
		}

		logger.Info("access",
			slog.String("method", c.Request.Method),
			slog.String("path", path),
			slog.Int("status", status),
			slog.Duration("duration", duration),
			slog.String("request_id", requestIDStr),
		)
	}
}

func panicRecoveryMiddleware(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				requestID, _ := c.Get("request_id")
				logger.Error("panic recovered",
					slog.String("method", c.Request.Method),
					slog.Any("request_id", requestID),
					slog.String("panic_type", fmt.Sprintf("%T", recovered)),
				)
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
			}
		}()
		c.Next()
	}
}
