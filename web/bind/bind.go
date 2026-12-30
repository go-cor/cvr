// Package bind 使用 Gin 绑定并按 DTO 的 binding 标签校验。返回 false 时 Handler 应立即返回。
package bind

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-cor/cvr/web/resp"
)

// Params 将请求参数绑定到 DTO 指针。GET 使用 form 标签读取 query；
// 非 GET 按 Content-Type 绑定，application/json 只读请求体，不合并 query。
func Params(c *gin.Context, r *resp.Responder, dst any) bool {
	return check(c, r, c.ShouldBind(dst), "请求参数错误")
}

// URI 按 uri 标签将路径参数绑定到独立的 DTO 指针。
func URI(c *gin.Context, r *resp.Responder, dst any) bool {
	return check(c, r, c.ShouldBindUri(dst), "路径参数错误")
}

func check(c *gin.Context, r *resp.Responder, err error, msg string) bool {
	if err == nil {
		return true
	}
	c.Abort()
	r.ErrResponse(c, http.StatusBadRequest, msg)
	return false
}
