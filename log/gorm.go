package log

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/utils"
)

// GORMConfig 的慢查询阈值为零时关闭慢查告警。
type GORMConfig struct {
	Level                     logger.LogLevel `json:"level"`
	SlowThreshold             time.Duration   `json:"slow_threshold"`
	IgnoreRecordNotFoundError bool            `json:"ignore_record_not_found_error"`
}

type gormLogger struct {
	cfg  GORMConfig
	log  *Logger
	base *zap.Logger
}

// GORM 创建独立适配器，输出仍受实例级别控制。
func (l *Logger) GORM(cfg GORMConfig) (logger.Interface, error) {
	if cfg.Level < logger.Silent || cfg.Level > logger.Info {
		return nil, errors.New("log: 无效的 GORM 日志级别")
	}
	if cfg.SlowThreshold < 0 {
		return nil, errors.New("log: 慢查询阈值不能为负数")
	}
	return &gormLogger{cfg: cfg, log: l, base: l.base.WithOptions(zap.WithCaller(false))}, nil
}

// LogMode 只调整副本，不影响原实例或其他会话。
func (g gormLogger) LogMode(level logger.LogLevel) logger.Interface {
	g.cfg.Level = level
	return &g
}

// ParamsFilter 在方言插值前移除绑定参数。
func (g *gormLogger) ParamsFilter(_ context.Context, sql string, _ ...any) (string, []any) {
	return sql, nil
}

// GORM 消息和参数可能含敏感值，只记录事件类别。
func (g *gormLogger) Info(ctx context.Context, _ string, _ ...any) {
	if g.cfg.Level >= logger.Info && g.log.level.Enabled(zap.InfoLevel) {
		g.write(ctx, g.base.Check(zap.InfoLevel, "GORM info"), utils.CallerFrame())
	}
}

func (g *gormLogger) Warn(ctx context.Context, _ string, _ ...any) {
	if g.cfg.Level >= logger.Warn && g.log.level.Enabled(zap.WarnLevel) {
		g.write(ctx, g.base.Check(zap.WarnLevel, "GORM warning"), utils.CallerFrame())
	}
}

// Error 只提取错误类型，避免驱动回显参数。
func (g *gormLogger) Error(ctx context.Context, _ string, args ...any) {
	if g.cfg.Level >= logger.Error && g.log.level.Enabled(zap.ErrorLevel) {
		field := zap.Skip()
		for _, arg := range args {
			if err, ok := arg.(error); ok {
				field = zap.String("error_type", fmt.Sprintf("%T", err))
				break
			}
		}
		g.write(ctx, g.base.Check(zap.ErrorLevel, "GORM error"), utils.CallerFrame(), field)
	}
}

// Trace 按错误、慢查、普通查询的顺序选择一次输出。
func (g *gormLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if g.cfg.Level <= logger.Silent {
		return
	}
	if err != nil && g.cfg.IgnoreRecordNotFoundError && errors.Is(err, logger.ErrRecordNotFound) {
		return
	}
	elapsed := time.Since(begin)
	var entry *zapcore.CheckedEntry
	switch {
	case err != nil:
		entry = g.base.Check(zap.ErrorLevel, "SQL error")
	case g.cfg.Level >= logger.Warn && g.cfg.SlowThreshold > 0 && elapsed > g.cfg.SlowThreshold:
		entry = g.base.Check(zap.WarnLevel, "slow SQL")
	case g.cfg.Level >= logger.Info:
		entry = g.base.Check(zap.InfoLevel, "SQL")
	}
	if entry == nil {
		return
	}
	// Scan 的 Recorder 可能已插值，只取行数。
	_, rows := fc()
	fields := []zap.Field{
		zap.Int64("rows", rows),
		zap.Float64("elapsed_ms", float64(elapsed)/float64(time.Millisecond)),
	}
	if err != nil {
		fields = append(fields, zap.String("error_type", fmt.Sprintf("%T", err)))
	}
	g.write(ctx, entry, utils.CallerFrame(), fields...)
}

// write 用 GORM 栈外的调用位置替代适配器位置。
func (g *gormLogger) write(ctx context.Context, entry *zapcore.CheckedEntry, frame runtime.Frame, fields ...zap.Field) {
	if entry != nil {
		entry.Caller = zapcore.NewEntryCaller(frame.PC, frame.File, frame.Line, frame.PC != 0)
		g.log.write(ctx, entry, fields)
	}
}
