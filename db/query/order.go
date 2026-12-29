package query

import (
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// OrderReq 排序参数，默认值由业务设置。
type OrderReq struct {
	Key         string `form:"orderKey" json:"orderKey"`
	Sort        string `form:"orderSort" json:"orderSort"`
	DefaultKey  string `form:"-" json:"-"`
	DefaultSort string `form:"-" json:"-"`
}

// OrderScope 仅按业务白名单映射的列排序。
func OrderScope(orderMap map[string]string, opt *OrderReq) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if opt == nil {
			return db
		}
		key := opt.Key
		if key == "" {
			key = opt.DefaultKey
		}
		column := orderMap[key]
		if key == "" || column == "" {
			return db
		}

		desc := strings.EqualFold(opt.DefaultSort, "DESC")
		switch strings.ToUpper(opt.Sort) {
		case "ASC":
			desc = false
		case "DESC":
			desc = true
		}
		return db.Order(clause.OrderByColumn{Column: clause.Column{Name: column}, Desc: desc})
	}
}
