package product

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"github.com/Ethan-y-free/shop-go/pkg/logger"
)

// Cache 是商品模块依赖的窄缓存接口，应用层用 pkg/cache.Cache 实现它。
type Cache interface {
	Get(ctx context.Context, key string) (value string, found bool, err error)
	Set(ctx context.Context, key, value string, ttl time.Duration) error
	Del(ctx context.Context, key string) error
	Incr(ctx context.Context, key string) (int64, error)
}

const (
	productDetailKeyPrefix = "product:detail:"
	productListVersionKey  = "product:list:version"
	productListKeyPrefix   = "product:list:"
	nilSentinel            = "__nil__"

	detailCacheTTL       = 5 * time.Minute
	detailCacheTTLJitter = time.Minute
	sentinelCacheTTL     = time.Minute

	listCacheTTL       = 2 * time.Minute
	listCacheTTLJitter = 30 * time.Second
	listCacheMaxPage   = 5
	listCachePageSize  = 20
)

func productDetailKey(id int64) string {
	return productDetailKeyPrefix + strconv.FormatInt(id, 10)
}

func detailCacheTTLWithJitter() time.Duration {
	return detailCacheTTL + time.Duration(rand.Int64N(int64(detailCacheTTLJitter)))
}

func listCacheTTLWithJitter() time.Duration {
	return listCacheTTL + time.Duration(rand.Int64N(int64(listCacheTTLJitter)))
}

// invalidateDetailCache 删除商品详情缓存，失败只记日志不影响主流程。
func (s *Service) invalidateDetailCache(ctx context.Context, id int64) {
	if s.cache == nil {
		return
	}
	key := productDetailKey(id)
	if err := s.cache.Del(ctx, key); err != nil {
		logger.Error("product cache: del detail failed", "key", key, "err", err)
	}
}

// bumpListVersion 递增列表缓存版本号，让所有旧列表 key 逻辑失效。
func (s *Service) bumpListVersion(ctx context.Context) {
	if s.cache == nil {
		return
	}
	if _, err := s.cache.Incr(ctx, productListVersionKey); err != nil {
		logger.Error("product cache: bump list version failed", "err", err)
	}
}

// InvalidateProducts 删除多个商品的详情缓存并递增列表版本。
// 订单模块扣减/回补库存后调用，避免详情/列表缓存里的库存长期过期。
func (s *Service) InvalidateProducts(ctx context.Context, ids ...int64) {
	if s.cache == nil || len(ids) == 0 {
		return
	}
	for _, id := range ids {
		s.invalidateDetailCache(ctx, id)
	}
	s.bumpListVersion(ctx)
}

// isListCacheable 只缓存常见、可枚举的列表查询：无关键字、前 5 页、默认页大小。
func isListCacheable(req *ListProductsReq) bool {
	if strings.TrimSpace(req.Keyword) != "" {
		return false
	}
	if req.Page < 1 || req.Page > listCacheMaxPage {
		return false
	}
	if req.PageSize != listCachePageSize {
		return false
	}
	return true
}

// listCacheKey 计算列表缓存 key；不可缓存或版本读取失败时返回 false。
func (s *Service) listCacheKey(ctx context.Context, req *ListProductsReq) (string, bool) {
	if s.cache == nil || !isListCacheable(req) {
		return "", false
	}
	version, err := s.currentListVersion(ctx)
	if err != nil {
		logger.Error("product cache: read list version failed", "err", err)
		return "", false
	}
	cat := req.CategoryID
	if cat < 0 {
		cat = 0
	}
	key := fmt.Sprintf("%sv%d:p%d:s%d:c%d:%s",
		productListKeyPrefix, version, req.Page, req.PageSize, cat, req.Sort)
	return key, true
}

// currentListVersion 读取全局列表版本号；key 不存在时通过 INCR 初始化为 1。
func (s *Service) currentListVersion(ctx context.Context) (int64, error) {
	raw, ok, err := s.cache.Get(ctx, productListVersionKey)
	if err != nil {
		return 0, err
	}
	if !ok {
		return s.cache.Incr(ctx, productListVersionKey)
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("invalid list version %q", raw)
	}
	return v, nil
}
