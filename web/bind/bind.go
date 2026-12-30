// Package bind 使用 Gin 绑定后按 validate 标签校验。返回 false 时 Handler 应立即返回。
package bind

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-cor/cvr/validate"
	"github.com/go-cor/cvr/web/resp"
)

// Params 将请求参数绑定到 DTO 指针。GET 使用 form 标签读取 query；
// 非 GET 按 Content-Type 绑定，application/json 只读请求体，不合并 query。
func Params(c *gin.Context, r *resp.Responder, dst any) bool {
	return check(c, r, dst, c.ShouldBind(dst), "请求参数错误")
}

// URI 按 uri 标签将路径参数绑定到独立的 DTO 指针。
func URI(c *gin.Context, r *resp.Responder, dst any) bool {
	return check(c, r, dst, c.ShouldBindUri(dst), "路径参数错误")
}

// check 仅在绑定成功后校验，不回显解析错误。
func check(c *gin.Context, r *resp.Responder, dst any, bindErr error, msg string) bool {
	if bindErr == nil {
		err := validate.Struct(dst)
		if err == nil {
			return true
		}
		msg = err.Error()
	}
	c.Abort()
	r.ErrResponse(c, http.StatusBadRequest, msg)
	return false
}
