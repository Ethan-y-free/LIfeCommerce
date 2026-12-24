// 限流
package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/Ethan-y-free/shop-go/pkg/cache"
	"github.com/Ethan-y-free/shop-go/pkg/logger"
	"github.com/Ethan-y-free/shop-go/pkg/response"
	"github.com/gin-gonic/gin"
)

// RateLimit 基于 Redis 的固定窗口限流：key 维度为 scope + 客户端 IP。
// INCR 与首次 EXPIRE 在 Lua 脚本中原子执行，避免限流 key 永不过期。
func RateLimit(store *cache.Cache, scope string, limit int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := "rate:" + scope + ":" + c.ClientIP()
		n, err := store.IncrWithTTL(c.Request.Context(), key, window)
		if err != nil {
			// 限流组件故障不阻塞主流程，记录日志后放行。
			logger.Error("rate limit: incr failed", "scope", scope, "err", err)
			c.Next()
			return
		}
		if limit > 0 && n > int64(limit) {
			c.Header("Retry-After", strconv.Itoa(int(window.Seconds())))
			response.AbortFail(c, http.StatusTooManyRequests, "请求过于频繁，请稍后再试")
			return
		}
		c.Next()
	}
}
