package config

import (
	"context"
	"errors"
	"log/slog"
	"reflect"

	"go.etcd.io/etcd/api/v3/mvccpb"
	clientv3 "go.etcd.io/etcd/client/v3"
)

// WatchEtcd 阻塞监听单键，将初值和后续有效 PUT 解码为独立的结构体 T，按序串行调用 apply。
// 仅后续 PUT 解码失败时告警并跳过；初值失败、删除、回调失败、监听中断、取消或客户端关闭时返回错误。
func WatchEtcd[T any](ctx context.Context, client *clientv3.Client, key string, apply func(T) error) error {
	switch {
	case client == nil || client.Watcher == nil || client.Ctx() == nil:
		return errors.New("config: 无效的 etcd 监听客户端")
	case apply == nil:
		return errors.New("config: 配置回调不能为空")
	case reflect.TypeFor[T]().Kind() != reflect.Struct:
		return errors.New("config: T 必须是配置结构体")
	case ctx == nil:
		return errors.New("config: context 不能为空")
	}

	// 客户端关闭后仍可能有已接收的事件，不能只等监听通道关闭。
	clientCtx := client.Ctx()
	watchErr := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := clientCtx.Err(); err != nil {
			return &configError{"etcd 客户端已关闭", err}
		}
		return nil
	}
	if err := watchErr(); err != nil {
		return err
	}
	resp, err := getEtcd(ctx, client, key)
	if err != nil {
		return err
	}
	revision := resp.Header.GetRevision()
	if revision <= 0 {
		return errors.New("config: etcd 配置修订号无效")
	}

	deliver := func(kv *mvccpb.KeyValue, initial bool) error {
		if err := watchErr(); err != nil {
			return err
		}
		var cfg T
		decodeErr := decode(ctx, kv.Value, reflect.ValueOf(&cfg).Elem())
		if err := watchErr(); err != nil {
			return err
		}
		if decodeErr != nil {
			if initial {
				return decodeErr
			}
			slog.Warn("config: 已跳过 etcd 配置更新", "revision", kv.ModRevision, "reason", decodeErr.Error())
		} else if err := apply(cfg); err != nil {
			return &configError{"配置回调失败", err}
		}
		return watchErr()
	}
	if err := deliver(resp.Kvs[0], true); err != nil {
		return err
	}

	watchCtx, cancel := context.WithCancel(clientv3.WithRequireLeader(ctx))
	defer cancel()
	ch := client.Watch(watchCtx, key, clientv3.WithRev(revision+1))
	if ch == nil {
		return errors.New("config: 未取得 etcd 监听通道")
	}
	for {
		var update clientv3.WatchResponse
		var ok bool
		select {
		case <-ctx.Done():
		case <-clientCtx.Done():
		case update, ok = <-ch:
		}
		if err := watchErr(); err != nil {
			return err
		}
		if !ok {
			return errors.New("config: etcd 配置监听意外关闭")
		}
		if err := update.Err(); err != nil {
			return &configError{"监听 etcd 配置失败", err}
		}
		for _, event := range update.Events {
			if event.GetType() == clientv3.EventTypeDelete {
				return errors.New("config: etcd 配置已删除")
			}
			if event.GetKv() == nil || event.Type != clientv3.EventTypePut {
				return errors.New("config: 无效的 etcd 配置事件")
			}
			if err := deliver(event.Kv, false); err != nil {
				return err
			}
		}
	}
}
