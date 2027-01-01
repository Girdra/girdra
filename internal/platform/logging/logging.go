package logging

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"go.girdra.dev/girdra/internal/message"
	"go.girdra.dev/girdra/internal/platform/config"
	"go.girdra.dev/girdra/internal/platform/httpproblem"
)

func NewLogger(lc fx.Lifecycle, cfg config.Config) (*zap.Logger, error) {
	zapConfig := zap.NewDevelopmentConfig()
	if cfg.Production() {
		zapConfig = zap.NewProductionConfig()
	}

	logger, err := zapConfig.Build()
	if err != nil {
		return nil, err
	}

	lc.Append(fx.Hook{OnStop: func(context.Context) error {
		err := logger.Sync()
		if errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOTTY) {
			return nil
		}

		return err
	}})

	return logger, nil
}

const correlationIDHeader = "X-Correlation-ID"

func CorrelationID() gin.HandlerFunc {
	return func(c *gin.Context) {
		value := c.GetHeader(correlationIDHeader)
		if !validCorrelationID(value) {
			value = newCorrelationID()
		}

		c.Set("correlation_id", value)
		c.Header(correlationIDHeader, value)
		c.Next()
	}
}

func validCorrelationID(value string) bool {
	if len(value) == 0 || len(value) > 128 {
		return false
	}

	for _, character := range value {
		if (character < 'a' || character > 'z') &&
			(character < 'A' || character > 'Z') &&
			(character < '0' || character > '9') &&
			character != '-' &&
			character != '_' &&
			character != '.' &&
			character != ':' {
			return false
		}
	}

	return true
}

func newCorrelationID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "generated"
	}

	return hex.EncodeToString(value[:])
}

func correlationIDValue(c *gin.Context) string {
	value, ok := c.Get("correlation_id")
	if !ok {
		return "unknown"
	}

	correlationID, ok := value.(string)
	if !ok || correlationID == "" {
		return "unknown"
	}

	return correlationID
}

// secretPathPrefixes are public routes whose next path segment is a bearer
// secret (calendar subscription token): logs keep only the prefix.
var secretPathPrefixes = []string{"/api/calendar/"}

// LoggedPath is the request path as it may be written to logs.
func LoggedPath(path string) string {
	for _, prefix := range secretPathPrefixes {
		if strings.HasPrefix(path, prefix) {
			return prefix + "[redacted]"
		}
	}

	return path
}

func Access(logger *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		started := time.Now()

		c.Next()

		status := c.Writer.Status()

		errorCount := len(c.Errors)
		if errorCount == 0 && status >= http.StatusBadRequest {
			errorCount = 1
		}

		fields := []zap.Field{
			zap.String("correlation_id", correlationIDValue(c)),
			zap.String("method", c.Request.Method),
			zap.String("path", LoggedPath(c.Request.URL.Path)),
			zap.Int("status", status),
			zap.Int("bytes", c.Writer.Size()),
			zap.Duration("latency", time.Since(started)),
			zap.String("client_ip", c.ClientIP()),
			zap.String("user_agent", c.Request.UserAgent()),
			zap.Int("error_count", errorCount),
		}

		logger.Info("HTTP request", fields...)

		// The response only says that the API log has the details: write the causes.
		if status >= http.StatusInternalServerError && len(c.Errors) > 0 {
			causes := make([]string, 0, len(c.Errors))
			for _, err := range c.Errors {
				causes = append(causes, err.Error())
			}

			logger.Error("HTTP server error",
				zap.String("correlation_id", correlationIDValue(c)),
				zap.String("method", c.Request.Method),
				zap.String("path", LoggedPath(c.Request.URL.Path)),
				zap.Int("status", status),
				zap.Strings("causes", causes),
			)
		}
	}
}

func Recovery(logger *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("HTTP panic recovered",
					zap.String("correlation_id", correlationIDValue(c)),
					zap.String("method", c.Request.Method),
					zap.String("path", LoggedPath(c.Request.URL.Path)),
					zap.String("client_ip", c.ClientIP()),
				)
				httpproblem.Abort(c, http.StatusInternalServerError, message.InternalError)
			}
		}()

		c.Next()
	}
}
