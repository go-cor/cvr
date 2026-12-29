package resp

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-cor/cvr/log"
	"go.uber.org/zap"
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

// Responder 使用注入的日志实例记录服务端错误。
type Responder struct {
	logger *log.Logger
}

// New 创建可跨请求复用的响应实例。
func New(logger *log.Logger) (*Responder, error) {
	if logger == nil {
		return nil, errors.New("resp: 日志实例不能为空")
	}
	return &Responder{logger: logger}, nil
}

// Ok 写入成功响应，空消息默认为 ok。
func (r *Responder) Ok(c *gin.Context, data any, msg string) {
	if msg == "" {
		msg = "ok"
	}
	r.writeJSON(c, http.StatusOK, CodeOk, Response{Code: CodeOk, Msg: msg, Data: data}, nil)
}

// writeJSON 只记录服务端错误的类型和码，不读取错误文本或响应内容。
func (r *Responder) writeJSON(c *gin.Context, status, code int, res any, err error) {
	if status >= 500 && status < 600 {
		errorType := "http_status"
		if err != nil {
			errorType = fmt.Sprintf("%T", err)
		}
		r.logger.Error(c.Request.Context(), "HTTP server error",
			zap.Int("status", status), zap.Int("code", code), zap.String("error_type", errorType))
	}
	c.JSON(status, res)
}

// ErrJson 原样写入自定义 JSON，业务码由调用方显式提供，仅用于日志。
func (r *Responder) ErrJson(c *gin.Context, status, code int, res any) {
	r.writeJSON(c, status, code, res, nil)
}

// ErrResponse 写入统一错误响应，msg 必须是可公开的提示。
func (r *Responder) ErrResponse(c *gin.Context, status int, msg string) {
	r.errResponse(c, status, msg, nil)
}

// errResponse 根据 HTTP 状态选择业务码，底层错误不写入响应。
func (r *Responder) errResponse(c *gin.Context, status int, msg string, err error) {
	code := CodeServerErr
	if status >= 400 && status < 500 {
		code = CodeClientErr
	}
	r.writeJSON(c, status, code, Response{Code: code, Msg: cmp.Or(msg, http.StatusText(status))}, err)
}

// HandleError 在写入错误响应后返回 true。defaultMsg 必须是可公开的提示。
func (r *Responder) HandleError(c *gin.Context, err error, defaultMsg string) bool {
	if err == nil {
		return false
	}

	status := http.StatusInternalServerError
	var msg string
	if business, ok := errors.AsType[*Response](err); ok && business != nil {
		switch business.Code {
		case CodeClientErr:
			status, msg = http.StatusBadRequest, business.Msg
		case CodeServerErr:
			msg = business.Msg
			if business.cause != nil {
				err = business.cause
			}
		}
	}
	r.errResponse(c, status, cmp.Or(msg, defaultMsg), err)
	return true
}

// Write 根据 err 写入一次响应，msg 仅用于成功时。
func (r *Responder) Write(c *gin.Context, data any, err error, msg string) {
	if !r.HandleError(c, err, "") {
		r.Ok(c, data, msg)
	}
}
