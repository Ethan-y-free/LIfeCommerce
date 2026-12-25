// pkg/response/response.go
package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// 业务码：与前端契约保持一致（0 成功；4xxxx 通用错误；51xxx 交易错误）。
const (
	CodeOK                 = 0
	CodeBadParam           = 40001
	CodeUnauthorized       = 40101
	CodeForbidden          = 40301
	CodeNotFound           = 40401
	CodeConflict           = 40901
	CodeRateLimit          = 42901
	CodeServerError        = 50001
	CodeStockNotEnough     = 51001
	CodeCouponUnavailable  = 51002
	CodeOrderStatusInvalid = 51003
	CodeDuplicateRequest   = 51004
)

// Body 是所有接口的统一响应体。
type Body struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, Body{Code: CodeOK, Message: "ok", Data: data})
}

func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, Body{Code: CodeOK, Message: "ok", Data: data})
}

func Fail(c *gin.Context, status int, msg string) {
	FailCode(c, status, codeForStatus(status), msg)
}

func FailCode(c *gin.Context, status, code int, msg string) {
	c.JSON(status, Body{Code: code, Message: msg})
}

func AbortFail(c *gin.Context, status int, msg string) {
	AbortFailCode(c, status, codeForStatus(status), msg)
}

func AbortFailCode(c *gin.Context, status, code int, msg string) {
	c.AbortWithStatusJSON(status, Body{Code: code, Message: msg})
}

func codeForStatus(status int) int {
	switch status {
	case http.StatusBadRequest:
		return CodeBadParam
	case http.StatusUnauthorized:
		return CodeUnauthorized
	case http.StatusForbidden:
		return CodeForbidden
	case http.StatusNotFound:
		return CodeNotFound
	case http.StatusConflict:
		return CodeConflict
	case http.StatusTooManyRequests:
		return CodeRateLimit
	default:
		if status >= 500 {
			return CodeServerError
		}
		return status
	}
}
