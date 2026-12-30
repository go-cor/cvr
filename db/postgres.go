package db

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// PostgresConfig 配置 PostgreSQL 连接池，时长单位为秒。
type PostgresConfig struct {
	DSN                    string           `json:"dsn"`
	MaxOpenConns           int              `json:"max_open_conns"`             // 0 不限连接数。
	MaxIdleConns           int              `json:"max_idle_conns"`             // 0 不保留空闲连接。
	ConnMaxLifetimeSeconds int64            `json:"conn_max_lifetime_seconds"`  // 0 不限寿命。
	ConnMaxIdleTimeSeconds int64            `json:"conn_max_idle_time_seconds"` // 0 不限空闲时间。
	Logger                 logger.Interface `json:"-"`
}

// NewPostgres 检查连接，成功后由调用方通过 DB() 获取并关闭连接池。
func NewPostgres(ctx context.Context, cfg PostgresConfig) (*gorm.DB, error) {
	if ctx == nil {
		return nil, errors.New("db: context 不能为空")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.DSN) == "" {
		return nil, errors.New("db: PostgreSQL DSN 不能为空")
	}
	if cfg.MaxOpenConns < 0 || cfg.MaxIdleConns < 0 {
		return nil, errors.New("db: 连接数不能为负数")
	}
	if cfg.MaxOpenConns > 0 && cfg.MaxIdleConns > cfg.MaxOpenConns {
		return nil, errors.New("db: 最大空闲连接数超过最大连接数")
	}
	for _, seconds := range []int64{cfg.ConnMaxLifetimeSeconds, cfg.ConnMaxIdleTimeSeconds} {
		if seconds < 0 || seconds > math.MaxInt64/int64(time.Second) {
			return nil, errors.New("db: 连接池时长超出范围")
		}
	}

	db, err := gorm.Open(postgres.Open(cfg.DSN), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               cfg.Logger,
	})
	if err != nil {
		// 驱动错误可能包含 DSN。
		return nil, errors.New("db: PostgreSQL 初始化失败")
	}
	pool, err := db.DB()
	if err != nil {
		return nil, err
	}
	pool.SetMaxOpenConns(cfg.MaxOpenConns)
	pool.SetMaxIdleConns(cfg.MaxIdleConns)
	pool.SetConnMaxLifetime(time.Duration(cfg.ConnMaxLifetimeSeconds) * time.Second)
	pool.SetConnMaxIdleTime(time.Duration(cfg.ConnMaxIdleTimeSeconds) * time.Second)

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err = pool.PingContext(ctx)
	if ctxErr := ctx.Err(); ctxErr != nil {
		err = ctxErr
	} else if err != nil {
		err = errors.New("db: PostgreSQL Ping 失败")
	}
	if err != nil {
		if pool.Close() != nil {
			err = errors.Join(err, errors.New("db: PostgreSQL 连接池关闭失败"))
		}
		return nil, err
	}
	return db, nil
}
