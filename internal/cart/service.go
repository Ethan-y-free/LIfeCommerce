package cart

import (
	"context"
	"fmt"
	"sort"

	"github.com/Ethan-y-free/shop-go/internal/product"
)

const maxQuantity = 99

// ProductReader 是购物车需要的商品读能力，由 product.Repository 实现。
type ProductReader interface {
	GetByIDs(ctx context.Context, ids []int64) ([]product.Product, error)
}

type Service struct {
	store    Store
	products ProductReader
}

func NewService(store Store, products ProductReader) *Service {
	return &Service{store: store, products: products}
}

func (s *Service) Get(ctx context.Context, userID int64) (*CartResp, error) {
	items, err := s.store.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.build(ctx, items)
}

// Add 增加商品数量；同一商品累加，结果受单商品上限和实时库存约束。
func (s *Service) Add(ctx context.Context, userID, productID int64, quantity int) (*CartResp, error) {
	if quantity < 1 || quantity > maxQuantity {
		return nil, fmt.Errorf("%w: quantity must be 1-%d", ErrInvalidParam, maxQuantity)
	}
	p, err := s.mustGetProduct(ctx, productID)
	if err != nil {
		return nil, err
	}
	if p.Status != product.StatusOnSale {
		return nil, fmt.Errorf("%w: product off sale", ErrInvalidParam)
	}

	current, err := s.store.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	want := current[productID] + quantity
	if want > maxQuantity {
		return nil, fmt.Errorf("%w: quantity exceeds %d", ErrInvalidParam, maxQuantity)
	}
	if want > p.Stock {
		return nil, ErrInsufficientStock
	}
	if err := s.store.Set(ctx, userID, productID, want); err != nil {
		return nil, err
	}
	return s.Get(ctx, userID)
}

// Update 覆盖数量；quantity=0 等价于移除。
func (s *Service) Update(ctx context.Context, userID, productID int64, quantity int) (*CartResp, error) {
	if quantity < 0 || quantity > maxQuantity {
		return nil, fmt.Errorf("%w: quantity must be 0-%d", ErrInvalidParam, maxQuantity)
	}
	if quantity == 0 {
		return s.Remove(ctx, userID, productID)
	}

	p, err := s.mustGetProduct(ctx, productID)
	if err != nil {
		return nil, err
	}
	if p.Status != product.StatusOnSale {
		return nil, fmt.Errorf("%w: product off sale", ErrInvalidParam)
	}
	if quantity > p.Stock {
		return nil, ErrInsufficientStock
	}
	if err := s.store.Set(ctx, userID, productID, quantity); err != nil {
		return nil, err
	}
	return s.Get(ctx, userID)
}

func (s *Service) Remove(ctx context.Context, userID, productID int64) (*CartResp, error) {
	if err := s.store.Delete(ctx, userID, productID); err != nil {
		return nil, err
	}
	return s.Get(ctx, userID)
}

func (s *Service) Clear(ctx context.Context, userID int64) error {
	return s.store.Clear(ctx, userID)
}

func (s *Service) mustGetProduct(ctx context.Context, productID int64) (*product.Product, error) {
	rows, err := s.products.GetByIDs(ctx, []int64{productID})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

// build 把 product_id -> quantity 补全为带实时价格/库存的视图，下架或库存不足标记不可用。
func (s *Service) build(ctx context.Context, items map[int64]int) (*CartResp, error) {
	resp := &CartResp{Items: make([]ItemResp, 0, len(items))}
	if len(items) == 0 {
		return resp, nil
	}

	ids := make([]int64, 0, len(items))
	for id := range items {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	rows, err := s.products.GetByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	productMap := make(map[int64]*product.Product, len(rows))
	for i := range rows {
		productMap[rows[i].ID] = &rows[i]
	}

	for _, id := range ids {
		p, ok := productMap[id]
		if !ok {
			continue // 商品已被物理删除，静默丢弃
		}
		qty := items[id]
		item := ItemResp{
			ProductID:   id,
			Name:        p.Name,
			ImageURL:    p.ImageURL,
			PriceCents:  p.PriceCents,
			Quantity:    qty,
			AmountCents: p.PriceCents * int64(qty),
			Stock:       p.Stock,
			Status:      p.Status,
			Available:   p.Status == product.StatusOnSale && p.Stock >= qty,
		}
		resp.Items = append(resp.Items, item)
		resp.TotalQuantity += qty
		resp.TotalAmountCents += item.AmountCents
	}
	return resp, nil
}
