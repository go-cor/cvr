package trace

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	oteltrace "go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/stats"
)

// Gin 建立入站 Span 并在业务处理前设置 X-Trace-ID，使用 r.Use(p.Gin()...) 注册。
func (p *Provider) Gin() gin.HandlersChain {
	middleware := otelgin.Middleware(p.service,
		otelgin.WithTracerProvider(p.tp),
		otelgin.WithPropagators(propagation.TraceContext{}),
		otelgin.WithMeterProvider(noop.NewMeterProvider()),
	)
	return gin.HandlersChain{middleware, setTraceIDHeader}
}

func setTraceIDHeader(c *gin.Context) {
	if sc := oteltrace.SpanContextFromContext(c.Request.Context()); sc.IsValid() {
		c.Header("X-Trace-ID", sc.TraceID().String())
	}
}

// HTTPTransport 包装出站传输，调用方需关闭响应体。
func (p *Provider) HTTPTransport(base http.RoundTripper) http.RoundTripper {
	return otelhttp.NewTransport(base,
		otelhttp.WithTracerProvider(p.tp),
		otelhttp.WithPropagators(propagation.TraceContext{}),
		otelhttp.WithMeterProvider(noop.NewMeterProvider()),
	)
}

// GRPCClientHandler 配合 grpc.WithStatsHandler 使用。
func (p *Provider) GRPCClientHandler() stats.Handler {
	return otelgrpc.NewClientHandler(p.grpcOptions()...)
}

// GRPCServerHandler 配合 grpc.StatsHandler 使用。
func (p *Provider) GRPCServerHandler() stats.Handler {
	return otelgrpc.NewServerHandler(p.grpcOptions()...)
}

func (p *Provider) grpcOptions() []otelgrpc.Option {
	return []otelgrpc.Option{
		otelgrpc.WithTracerProvider(p.tp),
		otelgrpc.WithPropagators(propagation.TraceContext{}),
		otelgrpc.WithMeterProvider(noop.NewMeterProvider()),
	}
}
