package update

// Field 向更新集合写入字段。
type Field func(map[string]any)

// Set 仅跳过 nil 指针，保留零值。
func Set[T any](column string, value *T) Field {
	return func(updates map[string]any) {
		if value != nil {
			updates[column] = *value
		}
	}
}

// Build 按顺序应用字段，返回可写的更新集合。
func Build(fields ...Field) map[string]any {
	updates := make(map[string]any, len(fields))
	for _, field := range fields {
		field(updates)
	}
	return updates
}
