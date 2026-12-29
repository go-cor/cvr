// Package trace 提供独立的 OTLP/gRPC 链路追踪。
package trace

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"strconv"
	"strings"
	"unicode"

	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// Config 使用 host:port 指定收集器，根采样比例必填。
type Config struct {
	ServiceName string   `json:"service_name"`
	Endpoint    string   `json:"endpoint"`
	SampleRatio *float64 `json:"sample_ratio"`
	Insecure    bool     `json:"insecure"` // 仅用于可信明文链路
}

// Provider 管理单个服务的追踪资源。
type Provider struct {
	service string
	tp      *sdktrace.TracerProvider
}

// New 创建批量导出器，不修改全局追踪配置。
func New(ctx context.Context, cfg Config) (*Provider, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cfg.ServiceName == "" || strings.TrimSpace(cfg.ServiceName) != cfg.ServiceName {
		return nil, errors.New("trace: 服务名不能为空或带首尾空白")
	}
	host, port, err := net.SplitHostPort(cfg.Endpoint)
	n, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || host == "" || strings.ContainsAny(host, `/\@?#`) || strings.ContainsFunc(host, unicode.IsSpace) || portErr != nil || n == 0 {
		return nil, errors.New("trace: 收集器地址必须为 host:port")
	}
	if cfg.SampleRatio == nil || !(*cfg.SampleRatio >= 0 && *cfg.SampleRatio <= 1) {
		return nil, errors.New("trace: 采样比例必填且须在 [0,1] 内")
	}

	creds := credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	if cfg.Insecure {
		creds = insecure.NewCredentials()
	}
	exporter, err := otlptracegrpc.New(ctx,
		otlptracegrpc.WithEndpoint(cfg.Endpoint),
		otlptracegrpc.WithTLSCredentials(creds),
	)
	if err != nil {
		return nil, err
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithResource(resource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceName(cfg.ServiceName))),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(*cfg.SampleRatio))),
		sdktrace.WithSpanProcessor(protocolProcessor{sdktrace.NewBatchSpanProcessor(exporter)}),
	)
	return &Provider{service: cfg.ServiceName, tp: tp}, nil
}

// Shutdown 在请求结束后刷新批量队列并关闭导出器。
func (p *Provider) Shutdown(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return p.tp.Shutdown(ctx)
}
