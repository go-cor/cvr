// Package log 提供独立的结构化日志实例。
package log

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

// Config 至少启用彩色终端或 JSON 文件之一。
type Config struct {
	Level      zapcore.Level `json:"level"`
	Console    bool          `json:"console"`
	Filename   string        `json:"filename"`
	MaxSize    int           `json:"max_size"` // 单文件上限（MB）
	MaxBackups int           `json:"max_backups"`
	MaxAge     int           `json:"max_age"` // 保留天数
	Compress   bool          `json:"compress"`
}

// Logger 的各输出共享实例级别。
type Logger struct {
	base  *zap.Logger
	level zap.AtomicLevel
	file  *lumberjack.Logger
	mu    sync.RWMutex
}

type output struct {
	log *Logger
	dst io.Writer
}

// Write 只在写出时加锁，避免字段编码回调重入死锁。
func (o output) Write(p []byte) (int, error) {
	o.log.mu.RLock()
	defer o.log.mu.RUnlock()
	if o.log.level.Level() == zapcore.InvalidLevel {
		return 0, os.ErrClosed
	}
	return o.dst.Write(p)
}

// New 创建日志实例，文件在首次写入时打开。
func New(cfg Config) (*Logger, error) {
	if !cfg.Console && cfg.Filename == "" {
		return nil, errors.New("log: 未指定输出")
	}
	if cfg.Filename != "" && strings.TrimSpace(cfg.Filename) == "" {
		return nil, errors.New("log: 文件名不能为空白")
	}
	if cfg.MaxSize < 0 || cfg.MaxBackups < 0 || cfg.MaxAge < 0 {
		return nil, errors.New("log: 轮转参数不能为负数")
	}
	l := &Logger{level: zap.NewAtomicLevel()}
	if err := l.SetLevel(cfg.Level); err != nil {
		return nil, err
	}
	enc := zap.NewProductionEncoderConfig()
	enc.EncodeTime = zapcore.ISO8601TimeEncoder
	enc.EncodeCaller = zapcore.FullCallerEncoder
	var cores []zapcore.Core
	if cfg.Filename != "" {
		l.file = &lumberjack.Logger{
			Filename:   cfg.Filename,
			MaxSize:    cfg.MaxSize,
			MaxBackups: cfg.MaxBackups,
			MaxAge:     cfg.MaxAge,
			Compress:   cfg.Compress,
		}
		sink := zapcore.AddSync(output{l, l.file})
		cores = append(cores, zapcore.NewCore(zapcore.NewJSONEncoder(enc), sink, l.level))
	}
	if cfg.Console {
		enc.EncodeLevel = zapcore.CapitalColorLevelEncoder
		sink := zapcore.AddSync(output{l, os.Stdout})
		cores = append(cores, zapcore.NewCore(zapcore.NewConsoleEncoder(enc), sink, l.level))
	}
	l.base = zap.New(zapcore.NewTee(cores...), zap.AddCaller(), zap.AddCallerSkip(1))
	return l, nil
}

// SetLevel 并发调整当前实例的最低级别。
func (l *Logger) SetLevel(level zapcore.Level) error {
	if level < zap.DebugLevel || level > zap.ErrorLevel {
		return errors.New("log: 级别须为 debug、info、warn 或 error")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.level.Level() == zapcore.InvalidLevel {
		return os.ErrClosed
	}
	l.level.SetLevel(level)
	return nil
}

func (l *Logger) Debug(ctx context.Context, msg string, fields ...zap.Field) {
	l.write(ctx, l.base.Check(zap.DebugLevel, msg), fields)
}

func (l *Logger) Info(ctx context.Context, msg string, fields ...zap.Field) {
	l.write(ctx, l.base.Check(zap.InfoLevel, msg), fields)
}

func (l *Logger) Warn(ctx context.Context, msg string, fields ...zap.Field) {
	l.write(ctx, l.base.Check(zap.WarnLevel, msg), fields)
}

func (l *Logger) Error(ctx context.Context, msg string, fields ...zap.Field) {
	l.write(ctx, l.base.Check(zap.ErrorLevel, msg), fields)
}

// write 在级别过滤后补充链路字段，不修改调用方切片。
func (l *Logger) write(ctx context.Context, entry *zapcore.CheckedEntry, fields []zap.Field) {
	if entry == nil {
		return
	}
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		fields = append([]zap.Field{
			zap.String("trace_id", sc.TraceID().String()),
			zap.String("span_id", sc.SpanID().String()),
		}, fields...)
	}
	entry.Write(fields...)
}

// Close 等待写入结束，防止轮转器再次打开文件。
func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.level.SetLevel(zapcore.InvalidLevel)
	if l.file != nil {
		return l.file.Close()
	}
	return nil
}
