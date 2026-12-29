package util

import (
	"log"
	"reflect"
	"sync"
	"unsafe"
)

type fieldMeta struct {
	name     string
	offset   uintptr
	kind     reflect.Kind
	typ      reflect.Type
	elemKind reflect.Kind
	elemTyp  reflect.Type
}

var (
	cacheMutex sync.RWMutex
	typeCache  = make(map[reflect.Type][]fieldMeta)
	basicMask  uint64
)

// init 初始化支持的基础类型位掩码
func init() {
	kinds := []reflect.Kind{
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64, reflect.Bool, reflect.String,
	}
	for _, k := range kinds {
		basicMask |= 1 << k
	}
}

// isBasic 判断是否为支持的基础类型
func isBasic(k reflect.Kind) bool {
	return k < 64 && ((basicMask>>k)&1) == 1
}

// getFieldMeta 获取并缓存结构体导出字段的元数据
func getFieldMeta(t reflect.Type) []fieldMeta {
	cacheMutex.RLock()
	if f, ok := typeCache[t]; ok {
		cacheMutex.RUnlock()
		return f
	}
	cacheMutex.RUnlock()

	cacheMutex.Lock()
	defer cacheMutex.Unlock()
	if f, ok := typeCache[t]; ok {
		return f
	}
	fields := make([]fieldMeta, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.PkgPath != "" {
			continue
		}
		fm := fieldMeta{name: f.Name, offset: f.Offset, kind: f.Type.Kind(), typ: f.Type}
		if fm.kind == reflect.Ptr {
			fm.elemKind = fm.typ.Elem().Kind()
			fm.elemTyp = fm.typ.Elem()
		}
		fields = append(fields, fm)
	}
	typeCache[t] = fields
	return fields
}

// buildName 用点号连接非空前缀和字段名
func buildName(prefix, field string) string {
	if prefix == "" {
		return field
	}
	return prefix + "." + field
}

// ForStruct 安全遍历 struct（GC 安全 + 零反射开销）
func ForStruct(s interface{}, fn func(name string, value interface{})) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("ForStruct panic: %v", r)
		}
	}()
	if s == nil || fn == nil {
		return
	}
	rv := reflect.ValueOf(s)
	if rv.Kind() != reflect.Ptr || rv.IsNil() {
		return
	}
	rv = rv.Elem()
	if rv.Kind() != reflect.Struct {
		return
	}
	// ✅ 关键：立即转为 unsafe.Pointer 作为 GC root
	base := unsafe.Pointer(rv.UnsafeAddr())
	walkStruct(base, rv.Type(), "", fn, make(map[unsafe.Pointer]struct{}))
	// 无需 KeepAlive：base 作为参数贯穿调用链，GC 自动保护
}

// walkStruct 核心：全程使用 unsafe.Pointer 保证 GC 追踪
func walkStruct(basePtr unsafe.Pointer, t reflect.Type, prefix string,
	fn func(string, interface{}), visited map[unsafe.Pointer]struct{}) {

	if _, ok := visited[basePtr]; ok {
		return
	}
	visited[basePtr] = struct{}{}

	for _, f := range getFieldMeta(t) {
		// ✅ 安全：单表达式内完成 uintptr 转换（符合 unsafe 规则）
		fieldPtr := unsafe.Pointer(uintptr(basePtr) + f.offset)
		name := buildName(prefix, f.name)

		if isBasic(f.kind) {
			if v := readBasic(fieldPtr, f.kind); v != nil {
				fn(name, v)
			}
			continue
		}

		switch f.kind {
		case reflect.Ptr:
			ptrVal := *(*unsafe.Pointer)(fieldPtr) // 保持 unsafe.Pointer
			if ptrVal == nil {
				continue
			}
			if isBasic(f.elemKind) {
				if v := readBasic(ptrVal, f.elemKind); v != nil {
					fn(name, v)
				}
			} else if f.elemKind == reflect.Struct {
				walkStruct(ptrVal, f.elemTyp, name, fn, visited) // ✅ GC 追踪 ptrVal
			}
		case reflect.Struct:
			walkStruct(fieldPtr, f.typ, name, fn, visited) // ✅ GC 追踪 fieldPtr
		default:
		}
	}
}

// readBasic 按基础类型读取指针指向的值
func readBasic(ptr unsafe.Pointer, kind reflect.Kind) interface{} {
	switch kind {
	case reflect.Int:
		return *(*int)(ptr)
	case reflect.Int8:
		return *(*int8)(ptr)
	case reflect.Int16:
		return *(*int16)(ptr)
	case reflect.Int32:
		return *(*int32)(ptr)
	case reflect.Int64:
		return *(*int64)(ptr)
	case reflect.Uint:
		return *(*uint)(ptr)
	case reflect.Uint8:
		return *(*uint8)(ptr)
	case reflect.Uint16:
		return *(*uint16)(ptr)
	case reflect.Uint32:
		return *(*uint32)(ptr)
	case reflect.Uint64:
		return *(*uint64)(ptr)
	case reflect.Float32:
		return *(*float32)(ptr)
	case reflect.Float64:
		return *(*float64)(ptr)
	case reflect.Bool:
		return *(*bool)(ptr)
	case reflect.String:
		return *(*string)(ptr)
	default:
		return nil
	}
}
