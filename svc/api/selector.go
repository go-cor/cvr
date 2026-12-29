package api

import (
	"context"
	"errors"
	"sync"

	"github.com/go-cor/cvr/svc/reg"
)

var (
	ErrNoInstance = errors.New("api: 服务无可用实例")
	ErrClosed     = errors.New("api: 选择器已关闭")
)

// Selector 为单个 HTTP 服务复用一份订阅。
type Selector struct {
	sub  *reg.Subscription
	done <-chan struct{}

	mu        sync.Mutex
	addresses []string
	next      int
}

// NewSelector 同步取得首轮快照，空集不影响后续发现。
func NewSelector(ctx context.Context, registry *reg.Registry, service string) (*Selector, error) {
	sub, err := registry.Watch(ctx, reg.API, service)
	if err != nil {
		return nil, err
	}
	return &Selector{sub: sub, done: ctx.Done(), addresses: <-sub.Updates()}, nil
}

// Next 按最新快照并发安全地轮询 host:port。
func (s *Selector) Next() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 订阅只保留最新快照，选址时读取，避免另起监听协程。
	for {
		select {
		case <-s.done:
			return "", ErrClosed
		case addresses, ok := <-s.sub.Updates():
			if !ok {
				return "", ErrClosed
			}
			s.addresses = addresses
		default:
			if len(s.addresses) == 0 {
				return "", ErrNoInstance
			}
			if s.next >= len(s.addresses) {
				s.next = 0
			}
			address := s.addresses[s.next]
			s.next++
			return address, nil
		}
	}
}

// Errors 返回订阅异常，订阅结束时关闭。
func (s *Selector) Errors() <-chan error { return s.sub.Errors() }

// Close 幂等关闭订阅，不关闭共享客户端。
func (s *Selector) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sub.Close()
	s.addresses = nil
}
