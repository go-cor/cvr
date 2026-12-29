package rpc

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/go-cor/cvr/svc/reg"
	"google.golang.org/grpc"
	"google.golang.org/grpc/balancer"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/resolver"
)

// NewClient 按服务名订阅 RPC 实例，不等待后端就绪。
// ctx 控制发现周期，连接由应用复用并关闭。
func NewClient(ctx context.Context, registry *reg.Registry, service string, creds credentials.TransportCredentials, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
	if isNil(creds) {
		return nil, errors.New("rpc: 传输凭据不能为空")
	}
	for _, opt := range opts {
		if isNil(opt) {
			return nil, errors.New("rpc: 连接选项不能为空")
		}
	}

	// 先校验服务名并取得首轮快照，再拼接解析目标。
	sub, err := registry.Watch(ctx, reg.RPC, service)
	if err != nil {
		return nil, err
	}
	b := &builder{ctx: ctx, registry: registry, first: sub}
	options := []grpc.DialOption{
		grpc.WithResolvers(b),
		grpc.WithNoProxy(),
		grpc.WithDefaultServiceConfig(`{"loadBalancingConfig":[{"round_robin":{}}]}`),
	}
	options = append(options, opts...)
	options = append(options, grpc.WithTransportCredentials(creds))
	conn, err := grpc.NewClient(b.Scheme()+":///"+service, options...)
	if err != nil {
		sub.Close()
		return nil, err
	}
	// 立即交给解析器管理，首次调用前关闭连接也会释放订阅。
	conn.Connect()
	return conn, nil
}

// 接口内的空指针也不能交给 gRPC 调用。
func isNil(value any) bool {
	v := reflect.ValueOf(value)
	return value == nil || v.Kind() == reflect.Pointer && v.IsNil()
}

type builder struct {
	ctx      context.Context
	registry *reg.Registry
	first    *reg.Subscription
}

func (*builder) Scheme() string { return "cvr" }

// 退出空闲时异步重订阅，不在 Build 内等待网络。
func (b *builder) Build(target resolver.Target, cc resolver.ClientConn, _ resolver.BuildOptions) (resolver.Resolver, error) {
	sub := b.first
	b.first = nil
	ctx, cancel := context.WithCancel(b.ctx)
	r := &watcher{cancel: cancel, done: make(chan struct{})}
	go r.run(ctx, cc, b.registry, target.Endpoint(), sub)
	return r, nil
}

type watcher struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// 实例变化由订阅推送，无需主动刷新。
func (*watcher) ResolveNow(resolver.ResolveNowOptions) {}

func (r *watcher) Close() {
	r.cancel()
	<-r.done
}

// 仅重试空闲后的首次读取，订阅建立后的断流由 reg 处理。
func (r *watcher) run(ctx context.Context, cc resolver.ClientConn, registry *reg.Registry, service string, sub *reg.Subscription) {
	defer close(r.done)
	defer r.cancel()
	for delay := 100 * time.Millisecond; sub == nil; delay = min(delay*2, 5*time.Second) {
		var err error
		sub, err = registry.Watch(ctx, reg.RPC, service)
		if err == nil {
			break
		}
		cc.ReportError(err)
		if errors.Is(err, context.Canceled) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
	defer sub.Close()
	defer update(cc, nil)
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case addresses, ok := <-sub.Updates():
			if !ok {
				return
			}
			update(cc, addresses)
		case err, ok := <-sub.Errors():
			if !ok {
				return
			}
			cc.ReportError(err)
		}
	}
}

// 每个实例独立轮询；空集也要下发，不能只报告错误。
func update(cc resolver.ClientConn, addresses []string) {
	endpoints := make([]resolver.Endpoint, len(addresses))
	for i, addr := range addresses {
		endpoints[i].Addresses = []resolver.Address{{Addr: addr}}
	}
	err := cc.UpdateState(resolver.State{Endpoints: endpoints})
	if len(endpoints) == 0 && errors.Is(err, balancer.ErrBadResolverState) {
		return
	}
	if err != nil {
		cc.ReportError(err)
	}
}
