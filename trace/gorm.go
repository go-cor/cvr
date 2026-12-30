package trace

import (
	"errors"

	"gorm.io/gorm"
	"gorm.io/plugin/opentelemetry/tracing"
)

// RegisterGORM 在 db 初始化时注册追踪，重复注册返回 gorm.ErrRegistered。
func (p *Provider) RegisterGORM(db *gorm.DB) error {
	if db == nil || db.Config == nil || db.Callback() == nil {
		return gorm.ErrInvalidDB
	}
	if p == nil || p.tp == nil {
		return errors.New("trace: Provider 未初始化")
	}
	return db.Use(tracing.NewPlugin(
		tracing.WithTracerProvider(p.tp),
		tracing.WithoutQueryVariables(),
		tracing.WithoutMetrics(),
	))
}
