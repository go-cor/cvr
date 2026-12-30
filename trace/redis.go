package trace

import (
	"errors"

	"github.com/redis/go-redis/extra/redisotel/v9"
	"github.com/redis/go-redis/v9"
)

// RegisterRedis 为 Redis 客户端注册追踪，启动时对每个客户端调用一次。
func (p *Provider) RegisterRedis(client *redis.Client) error {
	if client == nil {
		return errors.New("trace: Redis 客户端不能为空")
	}
	if p == nil || p.tp == nil {
		return errors.New("trace: Provider 未初始化")
	}
	return redisotel.InstrumentTracing(client,
		redisotel.WithTracerProvider(p.tp),
		redisotel.WithDBStatement(false),
	)
}
