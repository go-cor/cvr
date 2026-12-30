package cache

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisConfig 配置单个 Redis 客户端，连接池参数为零时沿用驱动设置。
type RedisConfig struct {
	Addr         string `json:"addr"`
	Username     string `json:"username"`
	Pwd          string `json:"pwd"`
	DB           *int   `json:"db"` // 区分未配置和 0 号库。
	PoolSize     int    `json:"pool_size"`
	MinIdleConns int    `json:"min_idle_conns"`
	MaxIdleConns int    `json:"max_idle_conns"`
}

// NewRedis 创建客户端并检查连接，成功后由调用方 Close。
func NewRedis(ctx context.Context, cfg RedisConfig) (*redis.Client, error) {
	if ctx == nil {
		return nil, errors.New("cache: context 不能为空")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.Addr) == "" {
		return nil, errors.New("cache: Redis 地址不能为空")
	}
	if cfg.DB == nil || *cfg.DB < 0 {
		return nil, errors.New("cache: Redis db 必须指定且不能为负数")
	}
	for _, n := range []int{cfg.PoolSize, cfg.MinIdleConns, cfg.MaxIdleConns} {
		if n < 0 || n > math.MaxInt32 {
			return nil, errors.New("cache: Redis 连接池参数超出范围")
		}
	}
	if cfg.PoolSize > 0 && cfg.MinIdleConns > cfg.PoolSize ||
		cfg.MaxIdleConns > 0 && cfg.MinIdleConns > cfg.MaxIdleConns {
		return nil, errors.New("cache: Redis 最小空闲连接数超过连接池大小或最大空闲连接数")
	}

	client := redis.NewClient(&redis.Options{
		Addr:                  cfg.Addr,
		Username:              cfg.Username,
		Password:              cfg.Pwd,
		DB:                    *cfg.DB,
		PoolSize:              cfg.PoolSize,
		MinIdleConns:          cfg.MinIdleConns,
		MaxIdleConns:          cfg.MaxIdleConns,
		ContextTimeoutEnabled: true,
	})
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// 主动取消时不等待套接字读超时。
	done := make(chan error, 1)
	go func() { done <- client.Ping(ctx).Err() }()
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		err = ctxErr
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("cache: Redis Ping 失败: %w", err), client.Close())
	}
	return client, nil
}
