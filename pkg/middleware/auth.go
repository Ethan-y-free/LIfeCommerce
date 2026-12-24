// 鉴权
package middleware

import (
	"net/http"
	"strings"

	"github.com/Ethan-y-free/shop-go/pkg/jwt"
	"github.com/Ethan-y-free/shop-go/pkg/response"
	"github.com/gin-gonic/gin"
)

// context key，集中定义避免散落字符串。
const (
	ctxUserID = "user_id"
	ctxRole   = "role"
)

func Auth(m *jwt.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := bearerToken(c.GetHeader("Authorization"))
		if token == "" {
			response.AbortFail(c, http.StatusUnauthorized, "未登录")
			return
		}

		claims, err := m.ParseAccess(c.Request.Context(), token)
		if err != nil {
			response.AbortFail(c, http.StatusUnauthorized, "登录已过期，请重新登录")
			return
		}

		c.Set(ctxUserID, claims.UserID)
		c.Set(ctxRole, claims.Role)
		c.Next()
	}
}

// Bearer 返回 Authorization 头里的原始令牌，handler 需要撤销/解析时使用。
func Bearer(c *gin.Context) string {
	return bearerToken(c.GetHeader("Authorization"))
}

func bearerToken(header string) string {
	if header == "" {
		return ""
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		return strings.TrimSpace(parts[1])
	}
	return ""
}

func UserID(c *gin.Context) (int64, bool) {
	v, ok := c.Get(ctxUserID)
	if !ok {
		return 0, false
	}
	id, ok := v.(int64)
	return id, ok
}

func Role(c *gin.Context) (string, bool) {
	v, ok := c.Get(ctxRole)
	if !ok {
		return "", false
	}
	role, ok := v.(string)
	return role, ok
}

// RequireRole 要求当前用户具备指定角色，必须挂在 Auth 之后。
func RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		current, ok := Role(c)
		if !ok || current != role {
			response.AbortFail(c, http.StatusForbidden, "无权限访问")
			return
		}
		c.Next()
	}
}
