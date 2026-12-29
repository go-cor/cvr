package resp

import (
	"cmp"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

const (
	CodeOk        = 0
	CodeClientErr = 10400
	CodeServerErr = 10500
)

// Response 是统一 JSON 响应。作为错误返回时，Msg 只能包含可公开的提示。
type Response struct {
	Code  int    `json:"code"`
	Msg   string `json:"msg"`
	Data  any    `json:"data,omitempty"`
	cause error
}

func (r *Response) Error() string { return r.Msg }

func (r *Response) Unwrap() error { return r.cause }

// ClientErr 返回带公开提示的客户端错误。
func ClientErr(msg string) error {
	return &Response{Code: CodeClientErr, Msg: msg}
}

// ServerErr 仅公开 msg，底层错误保留在错误链中。
func ServerErr(msg string, err error) error {
	return &Response{Code: CodeServerErr, Msg: msg, cause: err}
}

// Ok 写入成功响应，空消息默认为 ok。
func Ok(c *gin.Context, data any, msg string) {
	if msg == "" {
		msg = "ok"
	}
	c.JSON(http.StatusOK, Response{Code: CodeOk, Msg: msg, Data: data})
}

// ErrJson 按指定 HTTP 状态码写入可公开的 JSON 内容。
func ErrJson(c *gin.Context, status int, res any) {
	c.JSON(status, res)
}

// ErrResponse 写入统一错误响应，msg 必须是可公开的提示。
func ErrResponse(c *gin.Context, status int, msg string) {
	code := CodeServerErr
	if status >= 400 && status < 500 {
		code = CodeClientErr
	}
	ErrJson(c, status, Response{Code: code, Msg: cmp.Or(msg, http.StatusText(status))})
}

// HandleError 在写入错误响应后返回 true。defaultMsg 必须是可公开的提示。
func HandleError(c *gin.Context, err error, defaultMsg string) bool {
	if err == nil {
		return false
	}

	status := http.StatusInternalServerError
	var msg string
	var business *Response
	if errors.As(err, &business) && business != nil {
		switch business.Code {
		case CodeClientErr:
			status, msg = http.StatusBadRequest, business.Msg
		case CodeServerErr:
			msg = business.Msg
		}
	}
	ErrResponse(c, status, cmp.Or(msg, defaultMsg))
	return true
}

// Write 根据 err 写入一次响应，msg 仅用于成功时。
func Write(c *gin.Context, data any, err error, msg string) {
	if !HandleError(c, err, "") {
		Ok(c, data, msg)
	}
}
