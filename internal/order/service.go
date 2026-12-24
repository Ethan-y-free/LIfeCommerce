package order

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Ethan-y-free/shop-go/internal/coupon"
	"github.com/Ethan-y-free/shop-go/internal/product"
	"github.com/Ethan-y-free/shop-go/pkg/logger"
	"gorm.io/gorm"
)

const maxQtyPerItem = 99

// StockRepository 是订单需要的商品能力：读价格/库存 + 在事务内扣减/回补。
type StockRepository interface {
	GetByIDs(ctx context.Context, ids []int64) ([]product.Product, error)
	DeductStock(ctx context.Context, tx *gorm.DB, id int64, qty int) error
	ReturnStock(ctx context.Context, tx *gorm.DB, id int64, qty int) error
}

// CouponService 是订单需要的优惠券能力，由 coupon.Service 实现。
type CouponService interface {
	LockForOrder(ctx context.Context, tx *gorm.DB, userID int64, code string, totalCents int64) (int64, int64, error)
	ReleaseForOrder(ctx context.Context, tx *gorm.DB, userID, couponID int64) error
}

// PaymentRefunder 由 payment.Service 实现：在订单退款事务内把支付单置为 refunded。
type PaymentRefunder interface {
	RefundByOrderTx(ctx context.Context, tx *gorm.DB, orderNo string) error
}

// ProductCacheInvalidator 由 product.Service 实现：库存变化后清理商品缓存。
type ProductCacheInvalidator interface {
	InvalidateProducts(ctx context.Context, ids ...int64)
}

type Service struct {
	db           *gorm.DB
	repo         Repository
	stock        StockRepository
	coupons      CouponService
	payments     PaymentRefunder
	productCache ProductCacheInvalidator
	timeout      time.Duration
	// txRunner 允许单测注入轻量事务执行器；db 为 nil 时直接执行 fn(nil)。
	txRunner func(ctx context.Context, fn func(tx *gorm.DB) error) error
}

func NewService(db *gorm.DB, repo Repository, stock StockRepository, coupons CouponService, timeout time.Duration) *Service {
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	s := &Service{
		db:      db,
		repo:    repo,
		stock:   stock,
		coupons: coupons,
		timeout: timeout,
	}
	s.txRunner = func(ctx context.Context, fn func(tx *gorm.DB) error) error {
		if s.db == nil {
			return fn(nil)
		}
		return s.db.WithContext(ctx).Transaction(fn)
	}
	return s
}

// SetPaymentRefunder 注入退款能力，避免 order 与 payment 构造期循环依赖。
func (s *Service) SetPaymentRefunder(p PaymentRefunder) {
	s.payments = p
}

// SetProductCacheInvalidator 注入商品缓存失效能力（库存变化后清缓存）。
func (s *Service) SetProductCacheInvalidator(inv ProductCacheInvalidator) {
	s.productCache = inv
}

// Create 下单：无锁预校验 → 事务内 按 product_id 升序扣库存 → 核销券 → 落单。
// Idempotency-Key 通过 orders(user_id, idempotency_key) 唯一索引持久化保证幂等。
func (s *Service) Create(ctx context.Context, userID int64, req *CreateOrderReq, idempotencyKey string) (*OrderResp, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: request required", ErrInvalidParam)
	}
	key := strings.TrimSpace(idempotencyKey)
	if len(key) > 64 {
		return nil, fmt.Errorf("%w: idempotency key too long", ErrInvalidParam)
	}

	if key != "" {
		existing, err := s.repo.GetByIdempotencyKey(ctx, nil, userID, key)
		if err == nil {
			return ToOrderResp(existing), nil
		}
		if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
	}

	items, err := mergeAndValidateItems(req.Items)
	if err != nil {
		return nil, err
	}
	remark := strings.TrimSpace(req.Remark)
	if utf8.RuneCountInString(remark) > 255 {
		return nil, fmt.Errorf("%w: remark too long", ErrInvalidParam)
	}
	couponCode := strings.TrimSpace(req.CouponCode)
	if utf8.RuneCountInString(couponCode) > 32 {
		return nil, fmt.Errorf("%w: coupon code too long", ErrInvalidParam)
	}

	ids := make([]int64, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ProductID)
	}
	rows, err := s.stock.GetByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	pm := make(map[int64]*product.Product, len(rows))
	for i := range rows {
		pm[rows[i].ID] = &rows[i]
	}

	var total int64
	for _, it := range items {
		p, ok := pm[it.ProductID]
		if !ok {
			return nil, fmt.Errorf("%w: product not found", ErrNotFound)
		}
		if p.Status != product.StatusOnSale {
			return nil, fmt.Errorf("%w: product off sale", ErrInvalidParam)
		}
		if p.Stock < it.Quantity {
			return nil, ErrInsufficientStock
		}
		total += p.PriceCents * int64(it.Quantity)
	}
	if total <= 0 {
		return nil, fmt.Errorf("%w: invalid total", ErrInvalidParam)
	}

	// 按 product_id 升序扣库存，保证并发订单加锁顺序一致，避免死锁。
	sort.Slice(items, func(i, j int) bool { return items[i].ProductID < items[j].ProductID })

	var created *Order
	err = s.txRunner(ctx, func(tx *gorm.DB) error {
		for _, it := range items {
			if err := s.stock.DeductStock(ctx, tx, it.ProductID, it.Quantity); err != nil {
				if errors.Is(err, product.ErrInsufficientStock) || errors.Is(err, product.ErrNotFound) {
					return ErrInsufficientStock
				}
				return err
			}
		}

		var couponID *int64
		var discount int64
		if couponCode != "" {
			if s.coupons == nil {
				return ErrCouponUnavailable
			}
			id, d, err := s.coupons.LockForOrder(ctx, tx, userID, couponCode, total)
			if err != nil {
				if errors.Is(err, coupon.ErrUnavailable) ||
					errors.Is(err, coupon.ErrNotFound) ||
					errors.Is(err, coupon.ErrAlreadyClaimed) {
					return fmt.Errorf("%w: %v", ErrCouponUnavailable, err)
				}
				return err
			}
			if d < 0 || d > total {
				return ErrCouponUnavailable
			}
			couponID = &id
			discount = d
		}

		o := &Order{
			OrderNo:          NewOrderNo(),
			UserID:           userID,
			Status:           StatusPendingPayment,
			TotalAmountCents: total,
			DiscountCents:    discount,
			PayAmountCents:   total - discount,
			CouponID:         couponID,
			Remark:           remark,
			ExpiresAt:        time.Now().Add(s.timeout),
			Items:            make([]OrderItem, 0, len(items)),
		}
		if key != "" {
			k := key
			o.IdempotencyKey = &k
		}
		for _, it := range items {
			p := pm[it.ProductID]
			o.Items = append(o.Items, OrderItem{
				ProductID:   it.ProductID,
				ProductName: p.Name,
				PriceCents:  p.PriceCents,
				Quantity:    it.Quantity,
				AmountCents: p.PriceCents * int64(it.Quantity),
			})
		}
		if err := s.repo.Create(ctx, tx, o); err != nil {
			return err
		}
		created = o
		return nil
	})
	if err != nil {
		// 并发同 key 下单：唯一索引冲突导致整个事务回滚，回读已完成的那一单。
		if key != "" && isDuplicateKey(err) {
			if existing, getErr := s.repo.GetByIdempotencyKey(ctx, nil, userID, key); getErr == nil {
				return ToOrderResp(existing), nil
			}
		}
		return nil, err
	}
	s.invalidateOrderProducts(ctx, created.Items)
	return ToOrderResp(created), nil
}

func (s *Service) Get(ctx context.Context, userID int64, orderNo string) (*OrderResp, error) {
	o, err := s.repo.GetByNo(ctx, orderNo, true)
	if err != nil {
		return nil, err
	}
	if o.UserID != userID {
		return nil, ErrNotFound
	}
	return ToOrderResp(o), nil
}

func (s *Service) List(ctx context.Context, userID int64, req *ListOrdersReq) (*ListOrdersResp, error) {
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.PageSize <= 0 {
		req.PageSize = 20
	}
	if req.PageSize > 100 {
		req.PageSize = 100
	}
	if req.Status != "" && !ValidStatus(req.Status) {
		return nil, fmt.Errorf("%w: invalid status", ErrInvalidParam)
	}
	rows, total, err := s.repo.ListByUser(ctx, userID, req.Status, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	items := make([]OrderResp, 0, len(rows))
	for i := range rows {
		items = append(items, *ToOrderResp(&rows[i]))
	}
	return &ListOrdersResp{
		Items:    items,
		Page:     req.Page,
		PageSize: req.PageSize,
		Total:    total,
	}, nil
}

// Cancel 用户取消自己的待支付订单；重复取消幂等返回当前订单。
func (s *Service) Cancel(ctx context.Context, userID int64, orderNo string) (*OrderResp, error) {
	o, err := s.repo.GetByNo(ctx, orderNo, true)
	if err != nil {
		return nil, err
	}
	if o.UserID != userID {
		return nil, ErrNotFound
	}
	if o.Status == StatusCancelled {
		return ToOrderResp(o), nil
	}
	if o.Status != StatusPendingPayment {
		return nil, ErrInvalidStatus
	}
	if err := s.cancelOrder(ctx, o); err != nil {
		if errors.Is(err, ErrInvalidStatus) {
			if latest, getErr := s.repo.GetByNo(ctx, orderNo, true); getErr == nil && latest.Status == StatusCancelled {
				return ToOrderResp(latest), nil
			}
		}
		return nil, err
	}
	updated, err := s.repo.GetByNo(ctx, orderNo, true)
	if err != nil {
		return nil, err
	}
	return ToOrderResp(updated), nil
}

// AdminUpdateStatus 管理端推进订单状态（发货/完成/取消）。
func (s *Service) AdminUpdateStatus(ctx context.Context, orderNo, next string) (*OrderResp, error) {
	if !ValidStatus(next) {
		return nil, fmt.Errorf("%w: invalid status", ErrInvalidParam)
	}
	o, err := s.repo.GetByNo(ctx, orderNo, true)
	if err != nil {
		return nil, err
	}
	if o.Status == next {
		return ToOrderResp(o), nil
	}
	if !o.CanTransitionTo(next) {
		return nil, ErrInvalidStatus
	}

	switch {
	case o.Status == StatusPendingPayment && next == StatusCancelled:
		if err := s.cancelOrder(ctx, o); err != nil {
			return nil, err
		}
	case o.Status == StatusPaid && next == StatusCancelled:
		if err := s.refundOrder(ctx, o); err != nil {
			return nil, err
		}
	default:
		ok, err := s.repo.Transition(ctx, nil, orderNo, o.Status, next, nil)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrInvalidStatus
		}
	}

	updated, err := s.repo.GetByNo(ctx, orderNo, true)
	if err != nil {
		return nil, err
	}
	return ToOrderResp(updated), nil
}

// MarkPaidTx 由支付回调在事务内调用；重复回调幂等。
func (s *Service) MarkPaidTx(ctx context.Context, tx *gorm.DB, orderNo string) error {
	ok, err := s.repo.Transition(ctx, tx, orderNo, StatusPendingPayment, StatusPaid,
		map[string]any{"paid_at": gorm.Expr("NOW()")})
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	o, err := s.repo.GetByNo(ctx, orderNo, false)
	if err != nil {
		return err
	}
	if o.Status == StatusPaid {
		return nil
	}
	if o.Status == StatusCancelled {
		return ErrOrderCancelled
	}
	return ErrInvalidStatus
}

// GetForPay 供支付模块读取订单金额与状态。
func (s *Service) GetForPay(ctx context.Context, orderNo string) (*PayInfo, error) {
	o, err := s.repo.GetByNo(ctx, orderNo, false)
	if err != nil {
		return nil, err
	}
	return &PayInfo{
		OrderNo:        o.OrderNo,
		UserID:         o.UserID,
		Status:         o.Status,
		PayAmountCents: o.PayAmountCents,
	}, nil
}

// CancelExpired 后台关单：把超时未支付订单取消并回补库存/退券。
func (s *Service) CancelExpired(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		limit = 100
	}
	nos, err := s.repo.ListExpiredNo(ctx, time.Now(), limit)
	if err != nil {
		return 0, err
	}
	cancelled := 0
	for _, no := range nos {
		o, err := s.repo.GetByNo(ctx, no, true)
		if err != nil {
			logger.Error("order sweep: load expired order failed", "order_no", no, "err", err)
			continue
		}
		if o.Status != StatusPendingPayment {
			continue
		}
		if err := s.cancelOrder(ctx, o); err != nil {
			logger.Error("order sweep: cancel expired order failed", "order_no", no, "err", err)
			continue
		}
		cancelled++
	}
	return cancelled, nil
}

// cancelOrder 取消待支付订单：状态迁移 + 回补库存 + 退券在同一事务内完成。
func (s *Service) cancelOrder(ctx context.Context, o *Order) error {
	err := s.txRunner(ctx, func(tx *gorm.DB) error {
		ok, err := s.repo.Transition(ctx, tx, o.OrderNo, StatusPendingPayment, StatusCancelled,
			map[string]any{"cancelled_at": gorm.Expr("NOW()")})
		if err != nil {
			return err
		}
		if !ok {
			return ErrInvalidStatus
		}
		return s.restoreAssets(ctx, tx, o)
	})
	if err != nil {
		return err
	}
	s.invalidateOrderProducts(ctx, o.Items)
	return nil
}

// refundOrder 已支付订单取消/退款：状态迁移、回补库存、退券、支付单退款同一事务。
func (s *Service) refundOrder(ctx context.Context, o *Order) error {
	if s.payments == nil {
		return fmt.Errorf("order: payment refunder not configured")
	}
	err := s.txRunner(ctx, func(tx *gorm.DB) error {
		ok, err := s.repo.Transition(ctx, tx, o.OrderNo, StatusPaid, StatusCancelled,
			map[string]any{"cancelled_at": gorm.Expr("NOW()")})
		if err != nil {
			return err
		}
		if !ok {
			return ErrInvalidStatus
		}
		if err := s.restoreAssets(ctx, tx, o); err != nil {
			return err
		}
		return s.payments.RefundByOrderTx(ctx, tx, o.OrderNo)
	})
	if err != nil {
		return err
	}
	s.invalidateOrderProducts(ctx, o.Items)
	return nil
}

// invalidateOrderProducts 库存变化提交成功后清理相关商品缓存。
func (s *Service) invalidateOrderProducts(ctx context.Context, items []OrderItem) {
	if s.productCache == nil || len(items) == 0 {
		return
	}
	ids := make([]int64, 0, len(items))
	seen := make(map[int64]bool, len(items))
	for _, it := range items {
		if !seen[it.ProductID] {
			seen[it.ProductID] = true
			ids = append(ids, it.ProductID)
		}
	}
	s.productCache.InvalidateProducts(ctx, ids...)
}

func (s *Service) restoreAssets(ctx context.Context, tx *gorm.DB, o *Order) error {
	for _, it := range o.Items {
		if err := s.stock.ReturnStock(ctx, tx, it.ProductID, it.Quantity); err != nil {
			return err
		}
	}
	if o.CouponID != nil && s.coupons != nil {
		return s.coupons.ReleaseForOrder(ctx, tx, o.UserID, *o.CouponID)
	}
	return nil
}

// NewOrderNo 生成订单号：秒级时间戳 + 6 位随机数，order_no 唯一索引兜底。
func NewOrderNo() string {
	return fmt.Sprintf("%s%06d", time.Now().Format("20060102150405"), rand.IntN(1000000))
}

// mergeAndValidateItems 合并重复商品并校验数量边界，避免同一商品被拆成多行。
func mergeAndValidateItems(in []CreateItemReq) ([]CreateItemReq, error) {
	if len(in) == 0 || len(in) > 20 {
		return nil, fmt.Errorf("%w: items must be 1-20", ErrInvalidParam)
	}
	order := make([]int64, 0, len(in))
	merged := make(map[int64]int, len(in))
	for _, it := range in {
		if it.ProductID <= 0 || it.Quantity <= 0 || it.Quantity > maxQtyPerItem {
			return nil, fmt.Errorf("%w: invalid item", ErrInvalidParam)
		}
		if _, ok := merged[it.ProductID]; !ok {
			order = append(order, it.ProductID)
		}
		merged[it.ProductID] += it.Quantity
		if merged[it.ProductID] > maxQtyPerItem {
			return nil, fmt.Errorf("%w: quantity exceeds %d", ErrInvalidParam, maxQtyPerItem)
		}
	}
	out := make([]CreateItemReq, 0, len(order))
	for _, id := range order {
		out = append(out, CreateItemReq{ProductID: id, Quantity: merged[id]})
	}
	return out, nil
}
