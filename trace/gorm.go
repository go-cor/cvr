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
	return db.Use(gormPlugin{tracer: p.tp.Tracer("github.com/go-cor/cvr/trace/gorm")})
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
		{name: "gorm.create", before: c.Create().Before("*").Register, after: c.Create().After("*").Register},
		{name: "gorm.query", before: c.Query().Before("*").Register, after: c.Query().After("*").Register},
		{name: "gorm.update", before: c.Update().Before("*").Register, after: c.Update().After("*").Register},
		{name: "gorm.delete", before: c.Delete().Before("*").Register, after: c.Delete().After("*").Register},
		{name: "gorm.raw", before: c.Raw().Before("*").Register, after: c.Raw().After("*").Register},
		{name: "gorm.row", before: c.Row().Before("*").Register, after: c.Row().After("*").Register},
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

// start 从当前语句上下文创建子 span。
func (p gormPlugin) start(name string) func(*gorm.DB) {
	return func(db *gorm.DB) {
		stmt := db.Statement
		ctx, span := p.tracer.Start(stmt.Context, name, trace.WithSpanKind(trace.SpanKindClient))
		pushGORMSpan(stmt, ctx, span)
	}
}

// endGORM 只标记失败状态，不记录错误内容。
func endGORM(db *gorm.DB) {
	span := popGORMSpan(db.Statement)
	if span == nil {
		return
	}
	if db.Error != nil && !errors.Is(db.Error, gorm.ErrRecordNotFound) {
		span.SetStatus(codes.Error, "")
	}
	span.End()
}

// pushGORMSpan 保存本层上下文，供嵌套操作继承。
func pushGORMSpan(stmt *gorm.Statement, ctx context.Context, span trace.Span) {
	key := gormSpanKey{stmt: stmt}
	v, _ := stmt.Settings.Load(key)
	prev, _ := v.(*gormSpan)
	stmt.Settings.Store(key, &gormSpan{
		parent: stmt.Context,
		ctx:    ctx,
		span:   span,
		prev:   prev,
	})
	stmt.Context = ctx
}

// popGORMSpan 只恢复本层设置的上下文，保留其他回调的替换。
func popGORMSpan(stmt *gorm.Statement) trace.Span {
	key := gormSpanKey{stmt: stmt}
	v, _ := stmt.Settings.LoadAndDelete(key)
	s, ok := v.(*gormSpan)
	if !ok {
		return nil
	}
	if s.prev != nil {
		stmt.Settings.Store(key, s.prev)
	}
	if stmt.Context == s.ctx {
		stmt.Context = s.parent
	}
	return s.span
}
