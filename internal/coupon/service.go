package coupon

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
)

type Service struct {
	db   *gorm.DB
	repo Repository
	// txRunner 允许单测注入轻量事务执行器；db 为 nil 时直接执行 fn(nil)。
	txRunner func(ctx context.Context, fn func(tx *gorm.DB) error) error
}

func NewService(db *gorm.DB, repo Repository) *Service {
	s := &Service{db: db, repo: repo}
	s.txRunner = func(ctx context.Context, fn func(tx *gorm.DB) error) error {
		if s.db == nil {
			return fn(nil)
		}
		return s.db.WithContext(ctx).Transaction(fn)
	}
	return s
}

func (s *Service) Create(ctx context.Context, req *CreateCouponReq) (*Coupon, error) {
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	if code == "" || utf8.RuneCountInString(code) > 32 {
		return nil, fmt.Errorf("%w: invalid code", ErrInvalidParam)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return nil, fmt.Errorf("%w: invalid name", ErrInvalidParam)
	}
	switch req.Type {
	case TypeFixed, TypePercent:
	default:
		return nil, fmt.Errorf("%w: invalid type", ErrInvalidParam)
	}
	if req.Value <= 0 {
		return nil, fmt.Errorf("%w: value must be > 0", ErrInvalidParam)
	}
	if req.Type == TypePercent && req.Value > 100 {
		return nil, fmt.Errorf("%w: percent value must be 1-100", ErrInvalidParam)
	}
	if req.MinAmountCents < 0 {
		return nil, fmt.Errorf("%w: min_amount_cents must be >= 0", ErrInvalidParam)
	}
	if req.Total <= 0 {
		return nil, fmt.Errorf("%w: total must be > 0", ErrInvalidParam)
	}
	if req.PerUserLimit > 1 {
		return nil, fmt.Errorf("%w: per_user_limit must be 1", ErrInvalidParam)
	}
	perUserLimit := req.PerUserLimit
	if perUserLimit <= 0 {
		perUserLimit = 1
	}
	if req.StartAt.IsZero() || req.EndAt.IsZero() || !req.EndAt.After(req.StartAt) {
		return nil, fmt.Errorf("%w: end_at must be after start_at", ErrInvalidParam)
	}

	c := &Coupon{
		Code:           code,
		Name:           name,
		Type:           req.Type,
		Value:          req.Value,
		MinAmountCents: req.MinAmountCents,
		Total:          req.Total,
		PerUserLimit:   perUserLimit,
		StartAt:        req.StartAt,
		EndAt:          req.EndAt,
		Status:         StatusOn,
	}
	if err := s.repo.Create(ctx, nil, c); err != nil {
		return nil, err
	}
	return c, nil
}

// Claim 领取优惠券：先建用户券（唯一索引防重复），再占用发放名额，两步同一事务。
func (s *Service) Claim(ctx context.Context, userID int64, code string) (*Coupon, error) {
	code = normalizeCode(code)
	if code == "" {
		return nil, fmt.Errorf("%w: code required", ErrInvalidParam)
	}
	c, err := s.repo.GetByCode(ctx, nil, code)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if c.Status != StatusOn || now.Before(c.StartAt) || now.After(c.EndAt) {
		return nil, ErrUnavailable
	}

	err = s.txRunner(ctx, func(tx *gorm.DB) error {
		if _, err := s.repo.GetUserCoupon(ctx, tx, userID, c.ID); err == nil {
			return ErrAlreadyClaimed
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		uc := &UserCoupon{UserID: userID, CouponID: c.ID, Status: UCStatusUnused}
		if err := s.repo.CreateUserCoupon(ctx, tx, uc); err != nil {
			return err
		}
		ok, err := s.repo.ConsumeQuota(ctx, tx, c.ID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrUnavailable
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Service) Mine(ctx context.Context, userID int64) ([]MineItem, error) {
	return s.repo.ListMine(ctx, userID)
}

// LockForOrder 在订单事务内核销优惠券，返回券 ID 与折扣金额。
func (s *Service) LockForOrder(ctx context.Context, tx *gorm.DB, userID int64, code string, totalCents int64) (int64, int64, error) {
	code = normalizeCode(code)
	if code == "" {
		return 0, 0, ErrUnavailable
	}
	c, err := s.repo.GetByCode(ctx, tx, code)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return 0, 0, ErrUnavailable
		}
		return 0, 0, err
	}
	uc, err := s.repo.GetUserCoupon(ctx, tx, userID, c.ID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return 0, 0, ErrUnavailable
		}
		return 0, 0, err
	}
	if uc.Status == UCStatusUsed {
		return 0, 0, ErrUnavailable
	}
	now := time.Now()
	if c.Status != StatusOn || now.Before(c.StartAt) || now.After(c.EndAt) || totalCents < c.MinAmountCents {
		return 0, 0, ErrUnavailable
	}
	ok, err := s.repo.MarkUsed(ctx, tx, userID, c.ID)
	if err != nil {
		return 0, 0, err
	}
	if !ok {
		return 0, 0, ErrUnavailable
	}
	return c.ID, DiscountFor(c, totalCents), nil
}

// ReleaseForOrder 取消订单时退券并归还名额，两步都在调用方事务内。
func (s *Service) ReleaseForOrder(ctx context.Context, tx *gorm.DB, userID, couponID int64) error {
	ok, err := s.repo.RestoreUserCoupon(ctx, tx, userID, couponID)
	if err != nil {
		return err
	}
	if !ok {
		return nil // 已经是未使用状态，幂等返回
	}
	return s.repo.RestoreQuota(ctx, tx, couponID)
}

func normalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}
