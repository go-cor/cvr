package env

import (
	"errors"
	"sync/atomic"
)

// Mode 表示服务运行环境。
type Mode string

const (
	Dev  Mode = "development"
	Test Mode = "test"
	Prod Mode = "production"
)

var current atomic.Pointer[Mode]

// Init 在服务启动时设置运行环境，仅允许成功一次。
func Init(m Mode) error {
	if m != Dev && m != Test && m != Prod {
		return errors.New("env: 无效的运行环境")
	}
	if !current.CompareAndSwap(nil, &m) {
		return errors.New("env: 运行环境已初始化")
	}
	return nil
}

// Current 返回当前运行环境，未初始化时返回空字符串。
func Current() Mode {
	m := current.Load()
	if m == nil {
		return ""
	}
	return *m
}

// IsDev 判断是否为开发环境。
func IsDev() bool { return Current() == Dev }

// IsTest 判断是否为测试环境。
func IsTest() bool { return Current() == Test }

// IsProd 判断是否为生产环境。
func IsProd() bool { return Current() == Prod }
