package reg

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	clientv3 "go.etcd.io/etcd/client/v3"
)

// Subscription 订阅单个服务，实例表只由监听协程更新。
type Subscription struct {
	*operation
	updates   chan []string
	instances map[string]string
	revision  int64
}

// Watch 同步读取首轮快照，之后持续监听，直至取消 ctx 或调用 Close。
func (r *Registry) Watch(ctx context.Context, kind Kind, service string) (*Subscription, error) {
	ctx, op, err := r.start(ctx, kind, service)
	if err != nil {
		return nil, err
	}
	if op.client.Watcher == nil {
		op.cancel()
		return nil, errors.New("reg: etcd 监听客户端未初始化")
	}
	s := &Subscription{operation: op, updates: make(chan []string, 1)}
	if err := s.load(ctx); err != nil {
		op.cancel()
		return nil, err
	}
	go s.run(ctx)
	return s, nil
}

// Updates 返回排序去重的完整快照，可为空；慢消费者只保留最新一份。
func (s *Subscription) Updates() <-chan []string { return s.updates }

// Close 幂等取消并等待监听退出。
func (s *Subscription) Close() {
	s.cancel()
	<-s.done
}

// 断流或压缩后重拉，读取失败时不把故障当成空集。
func (s *Subscription) run(ctx context.Context) {
	defer s.finish()
	defer close(s.updates)
	for ctx.Err() == nil {
		err := s.listen(ctx)
		if !s.resume(ctx, err, s.load) {
			return
		}
	}
}

// 在同一次 Get 中取得实例表和后续监听的修订号。
func (s *Subscription) load(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	resp, err := s.client.Get(ctx, s.prefix, clientv3.WithPrefix())
	if err != nil {
		return fmt.Errorf("reg: 读取 %s 失败: %w", s.prefix, err)
	}
	s.revision = resp.Header.Revision
	s.instances = make(map[string]string, len(resp.Kvs))
	for _, kv := range resp.Kvs {
		s.put(string(kv.Key), string(kv.Value))
	}
	s.snapshot()
	return nil
}

// 从快照的下一修订号开始，每批事件只发布一次。
func (s *Subscription) listen(ctx context.Context) error {
	ctx, cancel := context.WithCancel(clientv3.WithRequireLeader(ctx))
	defer cancel()
	ch := s.client.Watch(ctx, s.prefix, clientv3.WithPrefix(), clientv3.WithRev(s.revision+1))
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case resp, ok := <-ch:
			if !ok {
				return fmt.Errorf("reg: 监听 %s 中断", s.prefix)
			}
			if err := resp.Err(); err != nil {
				return fmt.Errorf("reg: 监听 %s 失败: %w", s.prefix, err)
			}
			s.delay = 0
			if len(resp.Events) == 0 {
				continue
			}
			for _, event := range resp.Events {
				key := string(event.Kv.Key)
				switch event.Type {
				case clientv3.EventTypePut:
					s.put(key, string(event.Kv.Value))
				case clientv3.EventTypeDelete:
					delete(s.instances, key)
				}
			}
			s.snapshot()
		}
	}
}

// 非法更新移除该键的旧地址，错误单独通知。
func (s *Subscription) put(key, address string) {
	id, ok := strings.CutPrefix(key, s.prefix)
	if !ok || !namePattern.MatchString(id) || !validAddress(address) {
		delete(s.instances, key)
		publish(s.errs, fmt.Errorf("reg: 实例 %q 的键或地址无效", key))
		return
	}
	s.instances[key] = address
}

// 每份快照独立分配，调用方修改切片不影响后续结果。
func (s *Subscription) snapshot() {
	addresses := make([]string, 0, len(s.instances))
	for _, address := range s.instances {
		addresses = append(addresses, address)
	}
	slices.Sort(addresses)
	publish(s.updates, slices.Compact(addresses))
}
