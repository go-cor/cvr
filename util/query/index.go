package query

import "gorm.io/gorm"

// Eq 按 DAL 指定的列等值筛选，仅跳过 nil，保留零值。
func Eq[T any](column string, value *T) func(*gorm.DB) *gorm.DB {
	return compare(column, "=", value)
}

// Ne 筛选列值不等于指定值的记录。
func Ne[T any](column string, value *T) func(*gorm.DB) *gorm.DB {
	return compare(column, "<>", value)
}

// Gt 筛选列值大于指定值的记录。
func Gt[T any](column string, value *T) func(*gorm.DB) *gorm.DB {
	return compare(column, ">", value)
}

// Gte 筛选列值大于或等于指定值的记录。
func Gte[T any](column string, value *T) func(*gorm.DB) *gorm.DB {
	return compare(column, ">=", value)
}

// Lt 筛选列值小于指定值的记录。
func Lt[T any](column string, value *T) func(*gorm.DB) *gorm.DB {
	return compare(column, "<", value)
}

// Lte 筛选列值小于或等于指定值的记录。
func Lte[T any](column string, value *T) func(*gorm.DB) *gorm.DB {
	return compare(column, "<=", value)
}

// compare 仅跳过 nil，零值仍作为查询参数绑定。
func compare[T any](column, op string, value *T) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if value == nil {
			return db
		}
		return db.Where(column+" "+op+" ?", *value)
	}
}

// Like 按 DAL 指定的列做包含匹配，空串不参与筛选。
func Like(column, value string) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if value == "" {
			return db
		}
		return db.Where(column+" LIKE ?", "%"+value+"%")
	}
}
