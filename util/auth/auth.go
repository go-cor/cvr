package auth

import (
	"fmt"
)

// Auth 权限管理
type Auth struct {
	AuthList []string
	AuthObj  map[string]uint64
}

// NewAuth 构造函数
func NewAuth(authList []string) (*Auth, error) {
	if len(authList) > 64 {
		return nil, fmt.Errorf("permission count cannot exceed 64, got %d", len(authList))
	}
	seen := map[string]struct{}{}

	for _, v := range authList {
		if _, ok := seen[v]; ok {
			return nil, fmt.Errorf("duplicate permission: %s", v)
		}
		seen[v] = struct{}{}
	}

	a := &Auth{
		AuthList: authList,
		AuthObj:  make(map[string]uint64),
	}

	a.init()
	return a, nil
}

// 初始化权限映射
func (a *Auth) init() {
	for i, item := range a.AuthList {
		a.AuthObj[item] = 1 << i
	}
}

// Add 添加权限
func (a *Auth) Add(base uint64, arr []string) uint64 {
	for _, item := range arr {
		if v, ok := a.AuthObj[item]; ok {
			base |= v
		}
	}
	return base
}

// Del 删除权限
func (a *Auth) Del(base uint64, arr []string) uint64 {
	for _, item := range arr {
		if v, ok := a.AuthObj[item]; ok {
			base &= ^v
		}
	}
	return base
}

// AndHave 判断是否全部拥有
func (a *Auth) AndHave(base uint64, arr []string) bool {
	for _, item := range arr {
		if v, ok := a.AuthObj[item]; !ok || (base&v) == 0 {
			return false
		}
	}
	return true
}

// OrHave 判断是否拥有其中任意一个
func (a *Auth) OrHave(base uint64, arr []string) bool {
	for _, item := range arr {
		if v, ok := a.AuthObj[item]; ok && (base&v) != 0 {
			return true
		}
	}
	return false
}

// GetTxt 从数字反查有哪些权限
func (a *Auth) GetTxt(number uint64) []string {
	var result []string
	for _, item := range a.AuthList {
		if v, ok := a.AuthObj[item]; ok && (number&v) != 0 {
			result = append(result, item)
		}
	}
	return result
}
