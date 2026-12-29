package reg

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

// Kind 区分同名服务的 API 和 RPC 实例。
type Kind string

const (
	API Kind = "api"
	RPC Kind = "rpc"

	requestTimeout = 5 * time.Second
)

var (
	namePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)
	hostLabel   = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
)

// Registry 共享一个命名空间，客户端由调用方管理。
type Registry struct {
	client    *clientv3.Client
	namespace string
}

// New 借用已初始化的 etcd 客户端。
func New(client *clientv3.Client, namespace string) (*Registry, error) {
	if client == nil || client.Ctx() == nil || client.KV == nil {
		return nil, errors.New("reg: 需要已初始化的 etcd 客户端")
	}
	if !namePattern.MatchString(namespace) {
		return nil, errors.New("reg: 命名空间无效")
	}
	if err := client.Ctx().Err(); err != nil {
		return nil, fmt.Errorf("reg: etcd 客户端已关闭: %w", err)
	}
	return &Registry{client: client, namespace: namespace}, nil
}

// 只接受明确的单播 IP 或 DNS 主机名和非零数字端口。
func validAddress(address string) bool {
	if ap, err := netip.ParseAddrPort(address); err == nil {
		ip := ap.Addr()
		return ap.Port() != 0 && ip.Zone() == "" && (ip.IsGlobalUnicast() || ip.IsLoopback() || ip.IsLinkLocalUnicast())
	}
	host, port, _ := strings.Cut(address, ":")
	n, err := strconv.ParseUint(port, 10, 16)
	host = strings.TrimSuffix(host, ".")
	if err != nil || n == 0 || len(host) > 253 || strings.Trim(host, "0123456789.") == "" {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if !hostLabel.MatchString(label) {
			return false
		}
	}
	return true
}

// 每次注册或订阅独立管理取消、退避和错误通知。
type operation struct {
	client *clientv3.Client
	prefix string
	cancel context.CancelFunc
	done   chan struct{}
	errs   chan error
	delay  time.Duration
}

// 操作同时受调用方和共享客户端的生命周期约束。
func (r *Registry) start(ctx context.Context, kind Kind, service string) (context.Context, *operation, error) {
	if r == nil || r.client == nil || ctx == nil {
		return nil, nil, errors.New("reg: 注册中心和上下文不能为空")
	}
	if kind != API && kind != RPC {
		return nil, nil, errors.New("reg: 服务类型必须是 api 或 rpc")
	}
	if !namePattern.MatchString(service) {
		return nil, nil, errors.New("reg: 服务名无效")
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if err := r.client.Ctx().Err(); err != nil {
		return nil, nil, fmt.Errorf("reg: etcd 客户端已关闭: %w", err)
	}
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(r.client.Ctx(), cancel)
	return ctx, &operation{
		client: r.client,
		prefix: fmt.Sprintf("/%s/services/%s/%s/", r.namespace, kind, service),
		done:   make(chan struct{}),
		errs:   make(chan error, 1),
		cancel: func() {
			stop()
			cancel()
		},
	}, nil
}

// Errors 返回最近的未读错误，任务结束时关闭。
func (o *operation) Errors() <-chan error { return o.errs }

func (o *operation) finish() {
	o.cancel()
	close(o.errs)
	close(o.done)
}

// 通道容量为一且只有一个写者，慢消费者只需处理最新值。
func publish[T any](ch chan T, value T) {
	select {
	case <-ch:
	default:
	}
	ch <- value
}

// 仅在运行中断后重试，收到正常响应后重置退避。
func (o *operation) resume(ctx context.Context, err error, retry func(context.Context) error) bool {
	for ctx.Err() == nil {
		publish(o.errs, err)
		o.delay = min(max(o.delay*2, 100*time.Millisecond), 5*time.Second)
		select {
		case <-ctx.Done():
			return false
		case <-time.After(o.delay):
		}
		if err = retry(ctx); err == nil {
			return true
		}
	}
	return false
}
