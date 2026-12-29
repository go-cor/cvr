package config

import (
	"bytes"
	"context"
	"errors"
	"os"
	"reflect"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
	clientv3 "go.etcd.io/etcd/client/v3"
)

// LoadFile 读取指定路径的 YAML 配置，成功后整体替换 dst 指向的结构体。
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

// LoadEtcd 使用调用方的客户端读取指定键的 YAML 或 JSON，成功后整体替换 dst 指向的结构体。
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

// decode 只接受一份非空映射，不透传可能包含配置原文的解析错误。
func decode(ctx context.Context, data []byte, target reflect.Value) (err error) {
	file, err := parser.ParseBytes(data, 0)
	if err != nil || len(file.Docs) != 1 {
		return errors.New("config: 需要一份有效的 YAML 或 JSON 文档")
	}
	root, ok := file.Docs[0].Body.(*ast.MappingNode)
	if !ok || len(root.Values) == 0 {
		return errors.New("config: 配置必须是非空映射")
	}
	// 逐层拒绝非字符串键和 YAML 合并键，避免解码时静默丢弃整层字段。
	for _, node := range ast.Filter(ast.MappingValueType, root) {
		if node.(*ast.MappingValueNode).Key.Type() != ast.StringType {
			return errors.New("config: 各层映射仅支持字符串键，不支持 YAML 合并键")
		}
	}

	next := reflect.New(target.Type())
	decoder := yaml.NewDecoder(new(bytes.Buffer), yaml.DisallowUnknownField())
	// 严格解码内联 map 等不支持的字段时，go-yaml 可能触发反射 panic。
	defer func() {
		if recover() != nil {
			err = errors.New("config: 无法解码到目标结构体")
		}
	}()
	err = decoder.DecodeFromNodeContext(ctx, root, next.Interface())
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if err != nil {
		return errors.New("config: 配置解码失败")
	}
	target.Set(next.Elem())
	return nil
}
