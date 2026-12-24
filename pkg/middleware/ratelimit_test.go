package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Ethan-y-free/shop-go/pkg/cache"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
)

func newTestRateLimitRouter(t *testing.T, limit int) (*gin.Engine, *miniredis.Miniredis) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis.Run: %v", err)
	}
	t.Cleanup(mr.Close)
	c, err := cache.New(mr.Addr(), "", 0)
	if err != nil {
		t.Fatalf("cache.New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })

	r := gin.New()
	r.Use(RateLimit(c, "login", limit, time.Minute))
	r.GET("/probe", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})
	return r, mr
}

func doProbe(r *gin.Engine, ip string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/probe", nil)
	req.RemoteAddr = ip + ":12345"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestRateLimit(t *testing.T) {
	r, mr := newTestRateLimitRouter(t, 2)

	if w := doProbe(r, "1.2.3.4"); w.Code != http.StatusOK {
		t.Fatalf("request 1 status = %d, want 200", w.Code)
	}
	if w := doProbe(r, "1.2.3.4"); w.Code != http.StatusOK {
		t.Fatalf("request 2 status = %d, want 200", w.Code)
	}
	w := doProbe(r, "1.2.3.4")
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("request 3 status = %d, want 429", w.Code)
	}
	if got := w.Header().Get("Retry-After"); got != "60" {
		t.Fatalf("Retry-After = %q, want 60", got)
	}

	// 每个请求后 TTL 必须始终存在（Lua 原子设置）
	if ttl := mr.TTL("rate:login:1.2.3.4"); ttl <= 0 || ttl > time.Minute {
		t.Fatalf("rate key ttl = %v, want (0, 1m]", ttl)
	}

	// 不同 IP 互不影响
	if w := doProbe(r, "5.6.7.8"); w.Code != http.StatusOK {
		t.Fatalf("other ip status = %d, want 200", w.Code)
	}
}

func TestRateLimitDegradesOnRedisError(t *testing.T) {
	r, mr := newTestRateLimitRouter(t, 1)
	mr.Close() // Redis 不可用

	if w := doProbe(r, "1.2.3.4"); w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 when redis is down (fail open)", w.Code)
	}
}
