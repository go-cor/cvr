package trace

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc/stats"
)

// Gin 将入站链路写入 c.Request.Context()。
func (p *Provider) Gin() gin.HandlerFunc {
	return otelgin.Middleware(p.service,
		otelgin.WithTracerProvider(p.tp),
		otelgin.WithPropagators(propagation.TraceContext{}),
		otelgin.WithMeterProvider(noop.NewMeterProvider()),
	)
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
