package config

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"reflect"
	"strings"

	clientv3 "go.etcd.io/etcd/client/v3"
)

// LoadFile 读取指定路径的 JSON 配置，成功后整体替换 dst 指向的结构体。
func LoadFile(path string, dst any) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("config: 配置文件路径不能为空")
	}
	target, err := structTarget(dst)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return errors.New("config: 读取本地配置文件失败")
	}
	return decode(context.Background(), data, target)
}

// LoadEtcd 使用调用方的客户端读取指定键的 JSON 配置，成功后整体替换 dst 指向的结构体。
func LoadEtcd(ctx context.Context, client *clientv3.Client, key string, dst any) error {
	target, err := structTarget(dst)
	if err != nil {
		return err
	}
	resp, err := getEtcd(ctx, client, key)
	if err != nil {
		return err
	}
	return decode(ctx, resp.Kvs[0].Value, target)
}

// getEtcd 精确读取单键，保留同一次读取的快照修订号。
func getEtcd(ctx context.Context, client *clientv3.Client, key string) (*clientv3.GetResponse, error) {
	if ctx == nil {
		return nil, errors.New("config: context 不能为空")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if client == nil || client.KV == nil {
		return nil, errors.New("config: 无效的 etcd 客户端")
	}
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("config: etcd 配置键不能为空")
	}
	resp, err := client.Get(ctx, key)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if err != nil {
		return nil, &configError{"读取 etcd 配置失败", err}
	}
	if resp == nil || len(resp.Kvs) != 1 || resp.Kvs[0] == nil {
		return nil, errors.New("config: 未取得唯一的 etcd 配置")
	}
	return resp, nil
}

// 保留可检查的原始错误，但不把可能含配置值的错误文本带入日志。
type configError struct {
	message string
	cause   error
}

func (e *configError) Error() string { return "config: " + e.message }
func (e *configError) Unwrap() error { return e.cause }

func structTarget(dst any) (reflect.Value, error) {
	v := reflect.ValueOf(dst)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return reflect.Value{}, errors.New("config: 目标必须是非空结构体指针")
	}
	return v.Elem(), nil
}

// decode 只接受单个非空 JSON 对象，不透传可能包含配置原文的解析错误。
func decode(ctx context.Context, data []byte, target reflect.Value) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	first, err := dec.ReadToken()
	if err != nil || first.Kind() != '{' || dec.PeekKind() != '"' {
		return errors.New("config: 配置必须是非空 JSON 对象")
	}

	next := reflect.New(target.Type())
	err = json.Unmarshal(data, next.Interface(), json.RejectUnknownMembers(true))
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if err != nil {
		return errors.New("config: 配置解码失败")
	}
	target.Set(next.Elem())
	return nil
}
