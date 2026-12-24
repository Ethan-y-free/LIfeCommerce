package cart

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Ethan-y-free/shop-go/pkg/cache"
)

const (
	cartKeyPrefix = "cart:"
	cartTTL       = 7 * 24 * time.Hour
)

// Store 抽象购物车存储，默认实现是 Redis Hash；单测可替换为内存 fake。
type Store interface {
	Get(ctx context.Context, userID int64) (map[int64]int, error)
	Set(ctx context.Context, userID, productID int64, quantity int) error
	Delete(ctx context.Context, userID, productID int64) error
	Clear(ctx context.Context, userID int64) error
}

type redisStore struct {
	cache *cache.Cache
}

func NewRedisStore(c *cache.Cache) Store {
	return &redisStore{cache: c}
}

func cartKey(userID int64) string {
	return cartKeyPrefix + strconv.FormatInt(userID, 10)
}

func (s *redisStore) Get(ctx context.Context, userID int64) (map[int64]int, error) {
	raw, err := s.cache.HGetAll(ctx, cartKey(userID))
	if err != nil {
		return nil, fmt.Errorf("cart get: %w", err)
	}
	items := make(map[int64]int, len(raw))
	for field, val := range raw {
		id, err1 := strconv.ParseInt(field, 10, 64)
		qty, err2 := strconv.Atoi(val)
		if err1 != nil || err2 != nil {
			continue // 脏数据跳过
		}
		items[id] = qty
	}
	return items, nil
}

func (s *redisStore) Set(ctx context.Context, userID, productID int64, quantity int) error {
	key := cartKey(userID)
	field := strconv.FormatInt(productID, 10)
	if err := s.cache.HSet(ctx, key, field, strconv.Itoa(quantity), cartTTL); err != nil {
		return fmt.Errorf("cart set: %w", err)
	}
	return nil
}

func (s *redisStore) Delete(ctx context.Context, userID, productID int64) error {
	field := strconv.FormatInt(productID, 10)
	if err := s.cache.HDel(ctx, cartKey(userID), field); err != nil {
		return fmt.Errorf("cart delete: %w", err)
	}
	return nil
}

func (s *redisStore) Clear(ctx context.Context, userID int64) error {
	if err := s.cache.Del(ctx, cartKey(userID)); err != nil {
		return fmt.Errorf("cart clear: %w", err)
	}
	return nil
}
