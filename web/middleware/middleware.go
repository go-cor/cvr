// Package middleware 提供可独立注册的 Gin 中间件。
package middleware

import (
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-cor/cvr/log"
	"github.com/go-cor/cvr/web/resp"
	"go.uber.org/zap"
)

// 让响应日志能区分 panic 与普通 500，不保留原值。
type recoveredPanic struct{}

func (recoveredPanic) Error() string { return "HTTP panic recovered" }

// Recovery 捕获下游 panic，不读取 panic 内容。
func Recovery(responder *resp.Responder, logger *log.Logger) (gin.HandlerFunc, error) {
	if responder == nil || logger == nil {
		return nil, errors.New("middleware: 响应实例和日志实例不能为空")
	}
	return func(c *gin.Context) {
		defer func() {
			if recover() == nil {
				return
			}
			c.Abort()
			ctx := c.Request.Context()
			if c.Writer.Written() {
				logger.Warn(ctx, "HTTP panic after response",
					zap.Int("status", c.Writer.Status()), zap.Stack("stack"))
				return
			}

			// 仅在调试级别补充调用栈，错误由响应出口记录。
			logger.Debug(ctx, "HTTP panic recovered", zap.Stack("stack"))
			responder.HandleError(c, recoveredPanic{}, "")
		}()
		c.Next()
	}, nil
}

// AccessLog 在 Recovery 之前注册，以记录恢复后的状态。
func AccessLog(logger *log.Logger) (gin.HandlerFunc, error) {
	if logger == nil {
		return nil, errors.New("middleware: 日志实例不能为空")
	}
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		logger.Info(c.Request.Context(), "HTTP access",
			zap.String("method", c.Request.Method),
			zap.String("route", c.FullPath()),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("duration", time.Since(start)))
	}, nil
}
