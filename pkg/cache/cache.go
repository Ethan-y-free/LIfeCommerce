// pkg/cache/cache.go
package cache

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Cache 包装 Redis 客户端，提供连接生命周期管理。
type Cache struct {
	rdb *redis.Client
}

// Get 读取字符串。found=false 表示 key 不存在（miss 不是错误）。
func (c *Cache) Get(ctx context.Context, key string) (string, bool, error) {
	if c == nil || c.rdb == nil {
		return "", false, fmt.Errorf("cache: not initialized")
	}
	val, err := c.rdb.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("cache get %q: %w", key, err)
	}
	return val, true, nil
}

// Set 写入字符串并设置 TTL；ttl<=0 表示不过期。
func (c *Cache) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	if c == nil || c.rdb == nil {
		return fmt.Errorf("cache: not initialized")
	}
	if err := c.rdb.Set(ctx, key, value, ttl).Err(); err != nil {
		return fmt.Errorf("cache set %q: %w", key, err)
	}
	return nil
}

// Del 删除指定 key。
func (c *Cache) Del(ctx context.Context, key string) error {
	if c == nil || c.rdb == nil {
		return fmt.Errorf("cache: not initialized")
	}
	if err := c.rdb.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("cache del %q: %w", key, err)
	}
	return nil
}

// GetDel 原子读取并删除 key（Redis GETDEL），用于一次性 refresh token。
func (c *Cache) GetDel(ctx context.Context, key string) (string, bool, error) {
	if c == nil || c.rdb == nil {
		return "", false, fmt.Errorf("cache: not initialized")
	}
	val, err := c.rdb.GetDel(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("cache getdel %q: %w", key, err)
	}
	return val, true, nil
}

// Incr 对整数 key 自增 1，key 不存在时从 0 开始并返回 1。
func (c *Cache) Incr(ctx context.Context, key string) (int64, error) {
	if c == nil || c.rdb == nil {
		return 0, fmt.Errorf("cache: not initialized")
	}
	v, err := c.rdb.Incr(ctx, key).Result()
	if err != nil {
		return 0, fmt.Errorf("cache incr %q: %w", key, err)
	}
	return v, nil
}

// incrWithTTLScript 保证 INCR 和首次 EXPIRE 在同一原子脚本内完成，
// 避免"INCR 成功但 EXPIRE 失败导致 key 永不过期"。
var incrWithTTLScript = redis.NewScript(`
local current = redis.call("INCR", KEYS[1])
if current == 1 then
  redis.call("PEXPIRE", KEYS[1], ARGV[1])
end
return current
`)

// IncrWithTTL 原子自增并在首次创建时设置过期时间（默认用于限流计数）。
func (c *Cache) IncrWithTTL(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	if c == nil || c.rdb == nil {
		return 0, fmt.Errorf("cache: not initialized")
	}
	if ttl <= 0 {
		return 0, fmt.Errorf("cache incr with ttl %q: non-positive ttl", key)
	}
	ms := ttl.Milliseconds()
	if ms <= 0 {
		ms = 1
	}
	v, err := incrWithTTLScript.Run(ctx, c.rdb, []string{key}, ms).Int64()
	if err != nil {
		return 0, fmt.Errorf("cache incr with ttl %q: %w", key, err)
	}
	return v, nil
}

// Ping 检查 Redis 连通性，可用于健康检查接口。
func (c *Cache) Ping(ctx context.Context) error {
	if c == nil || c.rdb == nil {
		return fmt.Errorf("cache: not initialized")
	}
	return c.rdb.Ping(ctx).Err()
}

// HGetAll 读取整个 Hash，key 不存在时返回空 map。
func (c *Cache) HGetAll(ctx context.Context, key string) (map[string]string, error) {
	if c == nil || c.rdb == nil {
		return nil, fmt.Errorf("cache: not initialized")
	}
	m, err := c.rdb.HGetAll(ctx, key).Result()
	if err != nil {
		return nil, fmt.Errorf("cache hgetall %q: %w", key, err)
	}
	return m, nil
}

// HSet 写入 Hash 字段并刷新整个 key 的过期时间（ttl>0 时）。
func (c *Cache) HSet(ctx context.Context, key, field, value string, ttl time.Duration) error {
	if c == nil || c.rdb == nil {
		return fmt.Errorf("cache: not initialized")
	}
	pipe := c.rdb.TxPipeline()
	pipe.HSet(ctx, key, field, value)
	if ttl > 0 {
		pipe.Expire(ctx, key, ttl)
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("cache hset %q: %w", key, err)
	}
	return nil
}

// HDel 删除 Hash 的一个或多个字段。
func (c *Cache) HDel(ctx context.Context, key string, fields ...string) error {
	if c == nil || c.rdb == nil {
		return fmt.Errorf("cache: not initialized")
	}
	if err := c.rdb.HDel(ctx, key, fields...).Err(); err != nil {
		return fmt.Errorf("cache hdel %q: %w", key, err)
	}
	return nil
}

// New 创建 Redis 客户端并做一次 Ping 校验。
func New(addr, password string, db int) (*Cache, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DB:           db,
		DialTimeout:  5 * time.Second, // 建立 TCP 连接的超时
		ReadTimeout:  3 * time.Second, // 单次读命令结果的超时
		WriteTimeout: 3 * time.Second, // 单次写命令的超时
	})

	// 启动时 Ping 一次，尽早暴露地址错误 / 认证失败 / Redis 未启动
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	return &Cache{rdb: rdb}, nil
}

// Close 关闭 Redis 客户端连接池。
func (c *Cache) Close() error {
	if c == nil || c.rdb == nil {
		return nil
	}
	return c.rdb.Close()
}
