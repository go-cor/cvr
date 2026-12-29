package trace

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

// RegisterGORM 在 db 初始化时注册追踪，重复注册返回 gorm.ErrRegistered。
func (p *Provider) RegisterGORM(db *gorm.DB) error {
	if db == nil || db.Config == nil || db.Callback() == nil {
		return gorm.ErrInvalidDB
	}
	if p == nil || p.tp == nil {
		return errors.New("trace: Provider 未初始化")
	}
	return db.Use(gormPlugin{p.tp.Tracer("github.com/go-cor/cvr/trace/gorm")})
}

type gormPlugin struct{ tracer trace.Tracer }

func (gormPlugin) Name() string { return "cvr:trace" }

// Initialize 按 GORM 回调分类，不解析 SQL。
func (p gormPlugin) Initialize(db *gorm.DB) error {
	c := db.Callback()
	type register func(string, func(*gorm.DB)) error
	for _, op := range []struct {
		name          string
		before, after register
	}{
		{"gorm.create", c.Create().Before("*").Register, c.Create().After("*").Register},
		{"gorm.query", c.Query().Before("*").Register, c.Query().After("*").Register},
		{"gorm.update", c.Update().Before("*").Register, c.Update().After("*").Register},
		{"gorm.delete", c.Delete().Before("*").Register, c.Delete().After("*").Register},
		{"gorm.raw", c.Raw().Before("*").Register, c.Raw().After("*").Register},
		{"gorm.row", c.Row().Before("*").Register, c.Row().After("*").Register},
	} {
		if err := op.before(p.Name()+":start", p.start(op.name)); err != nil {
			return err
		}
		if err := op.after(p.Name()+":end", endGORM); err != nil {
			return err
		}
	}
	return nil
}

// GORM 克隆 Statement 时会复制 Settings，按原语句隔离回调栈。
type gormSpanKey struct{ stmt *gorm.Statement }

type gormSpan struct {
	parent, ctx context.Context
	span        trace.Span
	prev        *gormSpan
}

// start 逐层保存上下文，嵌套操作继承当前 span。
func (p gormPlugin) start(name string) func(*gorm.DB) {
	return func(db *gorm.DB) {
		stmt := db.Statement
		key := gormSpanKey{stmt}
		v, _ := stmt.Settings.Load(key)
		prev, _ := v.(*gormSpan)
		ctx, span := p.tracer.Start(stmt.Context, name, trace.WithSpanKind(trace.SpanKindClient))
		stmt.Settings.Store(key, &gormSpan{stmt.Context, ctx, span, prev})
		stmt.Context = ctx
	}
}

// endGORM 只结束本层 span，保留其他回调替换的上下文。
func endGORM(db *gorm.DB) {
	stmt := db.Statement
	key := gormSpanKey{stmt}
	v, _ := stmt.Settings.LoadAndDelete(key)
	s, ok := v.(*gormSpan)
	if !ok {
		return
	}
	if s.prev != nil {
		stmt.Settings.Store(key, s.prev)
	}
	if stmt.Context == s.ctx {
		stmt.Context = s.parent
	}
	if db.Error != nil && !errors.Is(db.Error, gorm.ErrRecordNotFound) {
		s.span.SetStatus(codes.Error, "")
	}
	s.span.End()
}
