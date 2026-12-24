package cache

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func newTestCache(t *testing.T) (*Cache, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis.Run: %v", err)
	}
	t.Cleanup(mr.Close)

	c, err := New(mr.Addr(), "", 0)
	if err != nil {
		t.Fatalf("cache.New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c, mr
}

func TestCacheGetSetDel(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()

	val, found, err := c.Get(ctx, "missing")
	if err != nil {
		t.Fatalf("Get missing error = %v", err)
	}
	if found || val != "" {
		t.Fatalf("Get missing = (%q, %v), want (\"\", false)", val, found)
	}

	if err := c.Set(ctx, "k", "v", 2*time.Second); err != nil {
		t.Fatalf("Set error = %v", err)
	}
	val, found, err = c.Get(ctx, "k")
	if err != nil {
		t.Fatalf("Get error = %v", err)
	}
	if !found || val != "v" {
		t.Fatalf("Get = (%q, %v), want (\"v\", true)", val, found)
	}

	mr.FastForward(3 * time.Second)
	val, found, err = c.Get(ctx, "k")
	if err != nil {
		t.Fatalf("Get after expiry error = %v", err)
	}
	if found || val != "" {
		t.Fatalf("Get after expiry = (%q, %v), want (\"\", false)", val, found)
	}

	if err := c.Set(ctx, "k2", "v2", time.Minute); err != nil {
		t.Fatalf("Set k2 error = %v", err)
	}
	if err := c.Del(ctx, "k2"); err != nil {
		t.Fatalf("Del error = %v", err)
	}
	_, found, err = c.Get(ctx, "k2")
	if err != nil {
		t.Fatalf("Get after Del error = %v", err)
	}
	if found {
		t.Fatal("k2 should be deleted")
	}
}

func TestCacheIncr(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	v, err := c.Incr(ctx, "counter")
	if err != nil {
		t.Fatalf("Incr error = %v", err)
	}
	if v != 1 {
		t.Fatalf("Incr = %d, want 1", v)
	}

	v, err = c.Incr(ctx, "counter")
	if err != nil {
		t.Fatalf("Incr second error = %v", err)
	}
	if v != 2 {
		t.Fatalf("Incr second = %d, want 2", v)
	}
}

func TestCacheGetDel(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	if err := c.Set(ctx, "k", "v", time.Minute); err != nil {
		t.Fatalf("Set error = %v", err)
	}
	val, found, err := c.GetDel(ctx, "k")
	if err != nil {
		t.Fatalf("GetDel error = %v", err)
	}
	if !found || val != "v" {
		t.Fatalf("GetDel = (%q, %v), want (\"v\", true)", val, found)
	}
	val, found, err = c.GetDel(ctx, "k")
	if err != nil {
		t.Fatalf("second GetDel error = %v", err)
	}
	if found || val != "" {
		t.Fatalf("second GetDel = (%q, %v), want (\"\", false)", val, found)
	}
}

func TestCacheIncrWithTTL(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()

	v, err := c.IncrWithTTL(ctx, "rate:k", time.Minute)
	if err != nil {
		t.Fatalf("IncrWithTTL error = %v", err)
	}
	if v != 1 {
		t.Fatalf("first IncrWithTTL = %d, want 1", v)
	}
	if ttl := mr.TTL("rate:k"); ttl <= 0 || ttl > time.Minute {
		t.Fatalf("ttl = %v, want (0, 1m]", ttl)
	}

	v, err = c.IncrWithTTL(ctx, "rate:k", time.Minute)
	if err != nil {
		t.Fatalf("second IncrWithTTL error = %v", err)
	}
	if v != 2 {
		t.Fatalf("second IncrWithTTL = %d, want 2", v)
	}

	mr.FastForward(2 * time.Minute)
	v, err = c.IncrWithTTL(ctx, "rate:k", time.Minute)
	if err != nil {
		t.Fatalf("after expire IncrWithTTL error = %v", err)
	}
	if v != 1 {
		t.Fatalf("after expire IncrWithTTL = %d, want 1", v)
	}
}

func TestCacheErrorsAfterClose(t *testing.T) {
	c, _ := newTestCache(t)
	if err := c.Close(); err != nil {
		t.Fatalf("Close error = %v", err)
	}

	if _, _, err := c.Get(context.Background(), "k"); err == nil {
		t.Fatal("Get after Close should fail")
	}
	if err := c.Set(context.Background(), "k", "v", time.Minute); err == nil {
		t.Fatal("Set after Close should fail")
	}
	if err := c.Del(context.Background(), "k"); err == nil {
		t.Fatal("Del after Close should fail")
	}
	if _, err := c.Incr(context.Background(), "k"); err == nil {
		t.Fatal("Incr after Close should fail")
	}
}

func TestCacheHash(t *testing.T) {
	c, mr := newTestCache(t)
	ctx := context.Background()

	m, err := c.HGetAll(ctx, "cart:1")
	if err != nil {
		t.Fatalf("HGetAll empty error = %v", err)
	}
	if len(m) != 0 {
		t.Fatalf("HGetAll empty = %v, want empty", m)
	}

	if err := c.HSet(ctx, "cart:1", "10", "2", time.Minute); err != nil {
		t.Fatalf("HSet error = %v", err)
	}
	if err := c.HSet(ctx, "cart:1", "11", "3", time.Minute); err != nil {
		t.Fatalf("HSet second error = %v", err)
	}
	m, err = c.HGetAll(ctx, "cart:1")
	if err != nil {
		t.Fatalf("HGetAll error = %v", err)
	}
	if m["10"] != "2" || m["11"] != "3" {
		t.Fatalf("HGetAll = %v", m)
	}
	if ttl := mr.TTL("cart:1"); ttl <= 0 || ttl > time.Minute {
		t.Fatalf("hash ttl = %v, want (0, 1m]", ttl)
	}

	if err := c.HDel(ctx, "cart:1", "10"); err != nil {
		t.Fatalf("HDel error = %v", err)
	}
	m, err = c.HGetAll(ctx, "cart:1")
	if err != nil {
		t.Fatalf("HGetAll after HDel error = %v", err)
	}
	if _, ok := m["10"]; ok || m["11"] != "3" {
		t.Fatalf("HGetAll after HDel = %v", m)
	}
}
