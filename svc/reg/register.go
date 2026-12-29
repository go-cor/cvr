package reg

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.etcd.io/etcd/api/v3/v3rpc/rpctypes"
	clientv3 "go.etcd.io/etcd/client/v3"
)

// Registration 独占一份租约，失租时自动重新注册。
type Registration struct {
	*operation
	address   string
	ttl       int64
	id        clientv3.LeaseID
	keepAlive <-chan *clientv3.LeaseKeepAliveResponse
	stopLease context.CancelFunc
	closeErr  error
}

// Register 注册已就绪的 host:port，ttl 单位为秒。取消 ctx 也会注销。
func (r *Registry) Register(ctx context.Context, kind Kind, service, address string, ttl int64) (*Registration, error) {
	if !validAddress(address) {
		return nil, errors.New("reg: 实例地址必须是有效的 host:port")
	}
	if ttl <= 0 {
		return nil, errors.New("reg: 租约秒数必须大于零")
	}
	ctx, op, err := r.start(ctx, kind, service)
	if err != nil {
		return nil, err
	}
	if op.client.Lease == nil {
		op.cancel()
		return nil, errors.New("reg: etcd 租约客户端未初始化")
	}
	reg := &Registration{operation: op, address: address, ttl: ttl}
	if err := reg.acquire(ctx); err != nil {
		op.cancel()
		return nil, err
	}
	go reg.run(ctx)
	return reg, nil
}

// 先启动续租，再用租约 ID 作为实例键，同址注册互不覆盖。
func (r *Registration) acquire(ctx context.Context) error {
	req, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	lease, err := r.client.Grant(req, r.ttl)
	if err != nil {
		return fmt.Errorf("reg: 申请租约失败: %w", err)
	}
	r.id = lease.ID
	leaseCtx, stop := context.WithCancel(ctx)
	r.stopLease = stop
	r.keepAlive, err = r.client.KeepAlive(leaseCtx, r.id)
	if err == nil {
		key := fmt.Sprintf("%s%d", r.prefix, r.id)
		_, err = r.client.Put(req, key, r.address, clientv3.WithLease(r.id))
	}
	if err != nil {
		r.revoke()
		return errors.Join(fmt.Errorf("reg: 注册实例失败: %w", err), r.closeErr)
	}
	return nil
}

// 只撤自己的租约，不按键删除可能已被替换的实例。
func (r *Registration) revoke() {
	r.stopLease()
	ctx, cancel := context.WithTimeout(r.client.Ctx(), time.Second)
	defer cancel()
	_, err := r.client.Revoke(ctx, r.id)
	r.closeErr = nil
	if err != nil && !errors.Is(err, rpctypes.ErrLeaseNotFound) {
		r.closeErr = fmt.Errorf("reg: 撤销租约 %d 失败: %w", r.id, err)
	}
}

// 续租和重注册串行执行，退出前完成最后一次撤租。
func (r *Registration) run(ctx context.Context) {
	defer r.finish()
	for {
		select {
		case <-ctx.Done():
		case resp := <-r.keepAlive:
			if resp != nil && resp.TTL > 0 {
				r.delay = 0
				continue
			}
		}
		r.revoke()
		err := errors.Join(fmt.Errorf("reg: 租约 %d 续租中断", r.id), r.closeErr)
		if !r.resume(ctx, err, r.acquire) {
			if r.closeErr != nil {
				publish(r.errs, r.closeErr)
			}
			return
		}
	}
}

// Close 幂等注销并返回撤租结果，不关闭 etcd 客户端。
func (r *Registration) Close() error {
	r.cancel()
	<-r.done
	return r.closeErr
}
