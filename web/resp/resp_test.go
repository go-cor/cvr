package resp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func wrapTwice(err error) error {
	return fmt.Errorf("outer: %w", fmt.Errorf("inner: %w", err))
}

// TestHandleError 验证业务错误和默认错误的状态码与公开消息。
func TestHandleError(t *testing.T) {
	cause := errors.New("private")
	for _, tc := range []struct {
		name   string
		err    error
		status int
		code   int
		msg    string
	}{
		{"TypedNil", (*Response)(nil), http.StatusInternalServerError, CodeServerErr, "default"},
		{"Direct", ClientErr("invalid"), http.StatusBadRequest, CodeClientErr, "invalid"},
		{"Wrapped", wrapTwice(ServerErr("failed", cause)), http.StatusInternalServerError, CodeServerErr, "failed"},
		{"Miss", wrapTwice(cause), http.StatusInternalServerError, CodeServerErr, "default"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			if !HandleError(c, tc.err, "default") {
				t.Fatal("HandleError returned false")
			}
			var got Response
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || got.Code != tc.code || got.Msg != tc.msg {
				t.Fatalf("got %d %s, want %d code=%d msg=%q", w.Code, w.Body, tc.status, tc.code, tc.msg)
			}
		})
	}
}

// BenchmarkResponseMatch 仅比较错误链匹配和非空检查，不计入包装和响应写入。
func BenchmarkResponseMatch(b *testing.B) {
	direct := ClientErr("invalid")
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"Direct", direct, true},
		{"Wrapped", wrapTwice(direct), true},
		{"Miss", wrapTwice(errors.New("private")), false},
	} {
		b.Run(tc.name+"/As", func(b *testing.B) {
			var matched bool
			for b.Loop() {
				var business *Response
				matched = errors.As(tc.err, &business) && business != nil
			}
			if matched != tc.want {
				b.Fatalf("matched = %t, want %t", matched, tc.want)
			}
		})
		b.Run(tc.name+"/AsType", func(b *testing.B) {
			var matched bool
			for b.Loop() {
				business, ok := errors.AsType[*Response](tc.err)
				matched = ok && business != nil
			}
			if matched != tc.want {
				b.Fatalf("matched = %t, want %t", matched, tc.want)
			}
		})
	}
}
