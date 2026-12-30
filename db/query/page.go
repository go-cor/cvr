package query

import "gorm.io/gorm"

// PaginationReq 分页请求。
type PaginationReq struct {
	Page     int `form:"page" validate:"omitempty,min=1" label:"页码"`
	PageSize int `form:"pageSize" validate:"omitempty,min=1,max=100" label:"每页条数"`
}

// SetDefaults 将非正的页码和每页条数分别设为 1 和 10。
func (p *PaginationReq) SetDefaults() {
	if p.Page <= 0 {
		p.Page = 1
	}
	if p.PageSize <= 0 {
		p.PageSize = 10
	}
}

// Paginate 按页查询，opt 为 nil 时跳过分页。
func Paginate(opt *PaginationReq) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if opt == nil {
			return db
		}
		opt.SetDefaults()
		offset := (opt.Page - 1) * opt.PageSize
		return db.Offset(offset).Limit(opt.PageSize)
	}
}
