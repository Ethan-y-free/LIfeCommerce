// internal/product/service.go
package product

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Ethan-y-free/shop-go/pkg/logger"
	"golang.org/x/sync/singleflight"
)

// Service 商品模块业务逻辑。
type Service struct {
	repo  Repository
	cache Cache
	sf    singleflight.Group
}

func NewService(repo Repository, cache Cache) *Service {
	return &Service{repo: repo, cache: cache}
}

// ---------- 分类 ----------

// ListCategories 返回启用中的分类。
func (s *Service) ListCategories(ctx context.Context) ([]CategoryResp, error) {
	list, err := s.repo.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	resp := make([]CategoryResp, 0, len(list))
	for i := range list {
		resp = append(resp, ToCategoryResp(&list[i]))
	}
	return resp, nil
}

// CreateCategory 创建分类。名称必填，重名由 DB 唯一索引兜底。
func (s *Service) CreateCategory(ctx context.Context, req *CreateCategoryReq) (*Category, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: name required", ErrInvalidParam)
	}
	if utf8.RuneCountInString(name) > 64 {
		return nil, fmt.Errorf("%w: name too long", ErrInvalidParam)
	}

	c := &Category{
		Name:   name,
		Sort:   req.Sort,
		Status: StatusOnSale,
	}
	if err := s.repo.CreateCategory(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// UpdateCategory 部分更新分类。
func (s *Service) UpdateCategory(ctx context.Context, id int64, req *UpdateCategoryReq) (*Category, error) {
	c, err := s.repo.GetCategory(ctx, id)
	if err != nil {
		return nil, err
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return nil, fmt.Errorf("%w: name required", ErrInvalidParam)
		}
		if utf8.RuneCountInString(name) > 64 {
			return nil, fmt.Errorf("%w: name too long", ErrInvalidParam)
		}
		c.Name = name
	}
	if req.Sort != nil {
		c.Sort = *req.Sort
	}
	if req.Status != nil {
		if !isValidStatus(*req.Status) {
			return nil, fmt.Errorf("%w: invalid status", ErrInvalidParam)
		}
		c.Status = *req.Status
	}

	if err := s.repo.UpdateCategory(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// DeleteCategory 软删除分类（status=0）。
func (s *Service) DeleteCategory(ctx context.Context, id int64) error {
	if err := s.repo.DeleteCategory(ctx, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// ---------- 商品 ----------

// ListProducts 分页查询在售商品，可缓存的白名单查询走 Redis。
func (s *Service) ListProducts(ctx context.Context, req *ListProductsReq) (*ListProductsResp, error) {
	// 分页默认值与上限
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 20
	}
	if req.PageSize > 100 {
		req.PageSize = 100
	}
	// sort 白名单
	switch req.Sort {
	case "new", "price_asc", "price_desc":
	default:
		req.Sort = "new"
	}

	key, cacheable := s.listCacheKey(ctx, req)
	if !cacheable {
		return s.listProductsFromDB(ctx, req)
	}

	if raw, found, err := s.cache.Get(ctx, key); err != nil {
		logger.Error("product cache: get list failed", "key", key, "err", err)
	} else if found {
		var resp ListProductsResp
		if err := json.Unmarshal([]byte(raw), &resp); err != nil {
			logger.Error("product cache: decode list failed", "key", key, "err", err)
		} else {
			return &resp, nil
		}
	}

	v, err, _ := s.sf.Do(key, func() (any, error) {
		resp, err := s.listProductsFromDB(ctx, req)
		if err != nil {
			return nil, err
		}
		raw, err := json.Marshal(resp)
		if err != nil {
			logger.Error("product cache: encode list failed", "key", key, "err", err)
			return resp, nil
		}
		if err := s.cache.Set(ctx, key, string(raw), listCacheTTLWithJitter()); err != nil {
			logger.Error("product cache: set list failed", "key", key, "err", err)
		}
		return resp, nil
	})
	if err != nil {
		return nil, err
	}
	resp, ok := v.(*ListProductsResp)
	if !ok || resp == nil {
		return nil, fmt.Errorf("product: unexpected list cache result %T", v)
	}
	return resp, nil
}

func (s *Service) listProductsFromDB(ctx context.Context, req *ListProductsReq) (*ListProductsResp, error) {
	list, total, err := s.repo.ListProducts(ctx, req)
	if err != nil {
		return nil, err
	}

	items := make([]ProductResp, 0, len(list))
	for i := range list {
		items = append(items, ToProductResp(&list[i]))
	}
	return &ListProductsResp{
		Items:    items,
		Page:     req.Page,
		PageSize: req.PageSize,
		Total:    total,
	}, nil
}

// GetProduct 只返回在售商品；命中缓存直接返回，miss 时 singleflight 合并回源。
func (s *Service) GetProduct(ctx context.Context, id int64) (*ProductResp, error) {
	if s.cache == nil {
		return s.loadProduct(ctx, id)
	}

	key := productDetailKey(id)
	if raw, found, err := s.cache.Get(ctx, key); err != nil {
		logger.Error("product cache: get detail failed", "key", key, "err", err)
	} else if found {
		if raw == nilSentinel {
			return nil, ErrNotFound
		}
		var resp ProductResp
		if err := json.Unmarshal([]byte(raw), &resp); err != nil {
			logger.Error("product cache: decode detail failed", "key", key, "err", err)
		} else {
			return &resp, nil
		}
	}

	v, err, _ := s.sf.Do(key, func() (any, error) {
		resp, err := s.loadProduct(ctx, id)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				if setErr := s.cache.Set(ctx, key, nilSentinel, sentinelCacheTTL); setErr != nil {
					logger.Error("product cache: set sentinel failed", "key", key, "err", setErr)
				}
			}
			return nil, err
		}
		raw, err := json.Marshal(resp)
		if err != nil {
			logger.Error("product cache: encode detail failed", "key", key, "err", err)
			return resp, nil
		}
		if err := s.cache.Set(ctx, key, string(raw), detailCacheTTLWithJitter()); err != nil {
			logger.Error("product cache: set detail failed", "key", key, "err", err)
		}
		return resp, nil
	})
	if err != nil {
		return nil, err
	}
	resp, ok := v.(*ProductResp)
	if !ok || resp == nil {
		return nil, fmt.Errorf("product: unexpected detail cache result %T", v)
	}
	return resp, nil
}

// loadProduct 从数据库读取在售商品，不存在或已下架统一返回 ErrNotFound。
func (s *Service) loadProduct(ctx context.Context, id int64) (*ProductResp, error) {
	p, err := s.repo.GetProduct(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if p.Status != StatusOnSale {
		return nil, ErrNotFound
	}
	resp := ToProductResp(p)
	return &resp, nil
}

// CreateProduct 校验分类存在、价格 > 0、库存 >= 0。
func (s *Service) CreateProduct(ctx context.Context, req *CreateProductReq) (*ProductResp, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: name required", ErrInvalidParam)
	}
	if utf8.RuneCountInString(name) > 128 {
		return nil, fmt.Errorf("%w: name too long", ErrInvalidParam)
	}
	if req.CategoryID <= 0 {
		return nil, fmt.Errorf("%w: category_id must be > 0", ErrInvalidParam)
	}
	if req.PriceCents <= 0 {
		return nil, fmt.Errorf("%w: price must be > 0", ErrInvalidParam)
	}
	if req.Stock < 0 {
		return nil, fmt.Errorf("%w: stock must be >= 0", ErrInvalidParam)
	}
	if utf8.RuneCountInString(req.ImageURL) > 512 {
		return nil, fmt.Errorf("%w: image_url too long", ErrInvalidParam)
	}
	if _, err := s.repo.GetCategory(ctx, req.CategoryID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("%w: category not found", ErrInvalidParam)
		}
		return nil, err
	}

	p := &Product{
		CategoryID:  req.CategoryID,
		Name:        name,
		Description: req.Description,
		PriceCents:  req.PriceCents,
		Stock:       req.Stock,
		Status:      StatusOnSale,
		ImageURL:    req.ImageURL,
	}
	if err := s.repo.CreateProduct(ctx, p); err != nil {
		return nil, err
	}
	s.invalidateDetailCache(ctx, p.ID)
	s.bumpListVersion(ctx)
	resp := ToProductResp(p)
	return &resp, nil
}

// UpdateProduct 部分更新：只更新非 nil 字段；改 category_id 时校验新分类存在。
func (s *Service) UpdateProduct(ctx context.Context, id int64, req *UpdateProductReq) (*ProductResp, error) {
	// 先确认商品存在
	if _, err := s.repo.GetProduct(ctx, id); err != nil {
		return nil, err
	}

	// 校验并规范化指针字段（name 会去空格）
	if err := validateUpdateProductReq(req); err != nil {
		return nil, err
	}

	// 转 fields，只放非 nil 字段
	fields := ToUpdateFields(req)
	if len(fields) == 0 {
		// 没有任何字段要更新，直接返回当前状态
		p, err := s.repo.GetProduct(ctx, id)
		if err != nil {
			return nil, err
		}
		resp := ToProductResp(p)
		return &resp, nil
	}

	// 校验新分类存在
	if req.CategoryID != nil {
		if _, err := s.repo.GetCategory(ctx, *req.CategoryID); err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil, fmt.Errorf("%w: category not found", ErrInvalidParam)
			}
			return nil, err
		}
	}

	if err := s.repo.UpdateProduct(ctx, id, fields); err != nil {
		return nil, err
	}
	s.invalidateDetailCache(ctx, id)
	s.bumpListVersion(ctx)

	// 重读，拿到 DB 里的最新完整状态（含 updated_at）
	p, err := s.repo.GetProduct(ctx, id)
	if err != nil {
		return nil, err
	}
	resp := ToProductResp(p)
	return &resp, nil
}

// DeleteProduct 软删除商品（status=0）。
func (s *Service) DeleteProduct(ctx context.Context, id int64) error {
	if err := s.repo.DeleteProduct(ctx, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	s.invalidateDetailCache(ctx, id)
	s.bumpListVersion(ctx)
	return nil
}

// ---------- 校验辅助 ----------

func isValidStatus(status int8) bool {
	return status == StatusOnSale || status == StatusOffSale
}

// validateUpdateProductReq 校验部分更新参数，并顺手规范化 name。
func validateUpdateProductReq(req *UpdateProductReq) error {
	if req.CategoryID != nil && *req.CategoryID <= 0 {
		return fmt.Errorf("%w: category_id must be > 0", ErrInvalidParam)
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return fmt.Errorf("%w: name required", ErrInvalidParam)
		}
		if utf8.RuneCountInString(name) > 128 {
			return fmt.Errorf("%w: name too long", ErrInvalidParam)
		}
		req.Name = &name
	}
	if req.PriceCents != nil && *req.PriceCents <= 0 {
		return fmt.Errorf("%w: price must be > 0", ErrInvalidParam)
	}
	if req.Stock != nil && *req.Stock < 0 {
		return fmt.Errorf("%w: stock must be >= 0", ErrInvalidParam)
	}
	if req.Status != nil && !isValidStatus(*req.Status) {
		return fmt.Errorf("%w: invalid status", ErrInvalidParam)
	}
	if req.ImageURL != nil && utf8.RuneCountInString(*req.ImageURL) > 512 {
		return fmt.Errorf("%w: image_url too long", ErrInvalidParam)
	}
	return nil
}
