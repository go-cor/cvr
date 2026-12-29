package trace

import (
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
)

// 官方埋点可能携带完整 URL 和错误原文，限制导出字段。
type protocolProcessor struct{ sdktrace.SpanProcessor }

func (p protocolProcessor) OnEnd(span sdktrace.ReadOnlySpan) {
	p.SpanProcessor.OnEnd(protocolSpan{span})
}

type protocolSpan struct{ sdktrace.ReadOnlySpan }

// Attributes 只保留协议、路由模板、方法和状态码。
func (s protocolSpan) Attributes() []attribute.KeyValue {
	var attrs []attribute.KeyValue
	for _, attr := range s.ReadOnlySpan.Attributes() {
		switch attr.Key {
		case semconv.HTTPRequestMethodKey, semconv.HTTPRouteKey, semconv.HTTPResponseStatusCodeKey,
			semconv.RPCSystemNameKey, semconv.RPCMethodKey, semconv.RPCStatusCodeKey:
			attrs = append(attrs, attr)
		}
	}
	return attrs
}

func (s protocolSpan) Status() sdktrace.Status {
	return sdktrace.Status{Code: s.ReadOnlySpan.Status().Code}
}

func (protocolSpan) Events() []sdktrace.Event { return nil }
func (protocolSpan) Links() []sdktrace.Link   { return nil }
