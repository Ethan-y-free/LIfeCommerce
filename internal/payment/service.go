package payment

import (
	"context"
	"errors"
	"fmt"

	"github.com/Ethan-y-free/shop-go/internal/order"
	"github.com/Ethan-y-free/shop-go/pkg/logger"
	"gorm.io/gorm"
)

// OrderGateway 是支付流程需要订单模块提供的能力，由 order.Service 实现。
type OrderGateway interface {
	GetForPay(ctx context.Context, orderNo string) (*order.PayInfo, error)
	MarkPaidTx(ctx context.Context, tx *gorm.DB, orderNo string) error
}

type Service struct {
	db       *gorm.DB
	provider Provider
	repo     Repository
	orders   OrderGateway
	// txRunner 允许单测注入轻量事务执行器；db 为 nil 时直接执行 fn(nil)。
	txRunner func(ctx context.Context, fn func(tx *gorm.DB) error) error
}

func NewService(db *gorm.DB, provider Provider, repo Repository, orders OrderGateway) *Service {
	s := &Service{db: db, provider: provider, repo: repo, orders: orders}
	s.txRunner = func(ctx context.Context, fn func(tx *gorm.DB) error) error {
		if s.db == nil {
			return fn(nil)
		}
		return s.db.WithContext(ctx).Transaction(fn)
	}
	return s
}

type CreateResp struct {
	PaymentNo   string `json:"payment_no"`
	OrderNo     string `json:"order_no"`
	AmountCents int64  `json:"amount_cents"`
	Status      string `json:"status"`
	PayURL      string `json:"pay_url"`
}

// Create 为订单创建支付单；同一订单重复调用返回同一个支付单。
func (s *Service) Create(ctx context.Context, userID int64, orderNo string) (*CreateResp, error) {
	info, err := s.orders.GetForPay(ctx, orderNo)
	if err != nil {
		return nil, err
	}
	if info.UserID != userID {
		return nil, order.ErrNotFound
	}
	if info.Status != order.StatusPendingPayment {
		return nil, ErrInvalidStatus
	}
	if info.PayAmountCents <= 0 {
		return nil, fmt.Errorf("%w: invalid order amount", ErrInvalidParam)
	}

	existing, err := s.repo.GetByOrderNo(ctx, nil, orderNo)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	result, err := s.provider.Create(ctx, CreateReq{
		OrderNo:     orderNo,
		AmountCents: info.PayAmountCents,
		Subject:     "订单 " + orderNo,
	})
	if err != nil {
		return nil, fmt.Errorf("create payment at provider: %w", err)
	}

	if existing == nil {
		p := &Payment{
			PaymentNo:   result.PaymentNo,
			OrderNo:     orderNo,
			Provider:    s.provider.Name(),
			AmountCents: info.PayAmountCents,
			Status:      StatusPending,
		}
		if err := s.repo.Create(ctx, nil, p); err != nil {
			// 并发下可能已被另一个请求创建，回读已有记录。
			got, getErr := s.repo.GetByOrderNo(ctx, nil, orderNo)
			if getErr != nil {
				return nil, err
			}
			existing = got
		} else {
			existing = p
		}
	} else if existing.Status == StatusFailed {
		ok, err := s.repo.UpdateStatus(ctx, nil, existing.PaymentNo, StatusFailed, StatusPending, nil)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrInvalidStatus
		}
		existing.Status = StatusPending
	}

	return &CreateResp{
		PaymentNo:   existing.PaymentNo,
		OrderNo:     existing.OrderNo,
		AmountCents: existing.AmountCents,
		Status:      existing.Status,
		PayURL:      result.PayURL,
	}, nil
}

// RefundByOrderTx 由订单退款事务调用：把已支付的支付单置为 refunded；已退款时幂等返回 nil。
func (s *Service) RefundByOrderTx(ctx context.Context, tx *gorm.DB, orderNo string) error {
	p, err := s.repo.GetByOrderNo(ctx, tx, orderNo)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return fmt.Errorf("payment: payment record missing for order %s", orderNo)
		}
		return err
	}
	switch p.Status {
	case StatusRefunded:
		return nil
	case StatusPaid:
		ok, err := s.repo.UpdateStatus(ctx, tx, p.PaymentNo, StatusPaid, StatusRefunded,
			map[string]any{"refunded_at": gorm.Expr("NOW()")})
		if err != nil {
			return err
		}
		if !ok {
			latest, getErr := s.repo.GetByOrderNo(ctx, tx, orderNo)
			if getErr == nil && latest.Status == StatusRefunded {
				return nil
			}
			return ErrInvalidStatus
		}
		return nil
	default:
		return ErrInvalidStatus
	}
}

// HandleCallback 处理支付渠道回调：验签 → 事务内去重 + 更新支付单 + 推进订单状态。
// 若订单已被超时关单/取消（迟到支付），事务内保留事件并把支付单记为已收款，
// 事务提交后向渠道发起退款并标记为 refunded，避免"钱扣了但本地回滚丢失"。
func (s *Service) HandleCallback(ctx context.Context, provider string, body []byte, signature string) error {
	if provider != s.provider.Name() {
		return fmt.Errorf("%w: unsupported provider", ErrNotFound)
	}
	ev, err := s.provider.VerifyCallback(body, signature)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidParam, err)
	}

	lateRefund := false
	var latePaymentNo string
	var lateAmount int64

	err = s.txRunner(ctx, func(tx *gorm.DB) error {
		// 先写去重表：唯一索引冲突说明这条事件已处理过。
		if err := s.repo.InsertEvent(ctx, tx, &Event{
			Provider: provider,
			EventID:  ev.ID,
			OrderNo:  ev.OrderNo,
			Payload:  string(body),
		}); err != nil {
			if !errors.Is(err, ErrDuplicateEvent) {
				return err
			}
			// 重复回调：如果上次迟到退款还没完成（支付单 paid + 订单 cancelled），重试补偿。
			p, getErr := s.repo.GetByOrderNo(ctx, tx, ev.OrderNo)
			if getErr == nil && p.Status == StatusPaid {
				info, infoErr := s.orders.GetForPay(ctx, ev.OrderNo)
				if infoErr == nil && info.Status == order.StatusCancelled {
					lateRefund = true
					latePaymentNo = p.PaymentNo
					lateAmount = p.AmountCents
				}
			}
			return nil
		}

		p, err := s.repo.GetByOrderNo(ctx, tx, ev.OrderNo)
		if err != nil {
			return err
		}
		if p.PaymentNo != ev.PaymentNo {
			return fmt.Errorf("%w: payment_no mismatch", ErrInvalidParam)
		}
		if p.AmountCents != ev.AmountCents {
			return fmt.Errorf("%w: amount mismatch", ErrInvalidParam)
		}

		switch ev.Type {
		case EventSucceeded:
			ok, err := s.repo.UpdateStatus(ctx, tx, ev.PaymentNo, StatusPending, StatusPaid,
				map[string]any{"paid_at": gorm.Expr("NOW()")})
			if err != nil {
				return err
			}
			if !ok {
				latest, getErr := s.repo.GetByOrderNo(ctx, tx, ev.OrderNo)
				if getErr != nil {
					return getErr
				}
				if latest.Status != StatusPaid {
					return ErrInvalidStatus
				}
			}
			if err := s.orders.MarkPaidTx(ctx, tx, ev.OrderNo); err != nil {
				if errors.Is(err, order.ErrOrderCancelled) {
					// 迟到支付：事件已记录、支付单已置 paid，提交事务后走退款。
					lateRefund = true
					latePaymentNo = ev.PaymentNo
					lateAmount = ev.AmountCents
					return nil
				}
				return err
			}
			return nil
		case EventFailed:
			if _, err := s.repo.UpdateStatus(ctx, tx, ev.PaymentNo, StatusPending, StatusFailed, nil); err != nil {
				return err
			}
			return nil
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !lateRefund {
		return nil
	}
	return s.refundLatePayment(ctx, ev.OrderNo, latePaymentNo, lateAmount)
}

// refundLatePayment 对迟到支付做退款补偿：先调渠道退款（幂等），再把支付单置为 refunded。
// 任一步失败都返回错误，让渠道重复回调时通过重复事件分支重试。
func (s *Service) refundLatePayment(ctx context.Context, orderNo, paymentNo string, amountCents int64) error {
	if _, err := s.provider.Refund(ctx, RefundReq{
		PaymentNo:   paymentNo,
		OrderNo:     orderNo,
		AmountCents: amountCents,
	}); err != nil {
		return fmt.Errorf("refund late payment %s: %w", paymentNo, err)
	}
	ok, err := s.repo.UpdateStatus(ctx, nil, paymentNo, StatusPaid, StatusRefunded,
		map[string]any{"refunded_at": gorm.Expr("NOW()")})
	if err != nil {
		return err
	}
	if !ok {
		latest, getErr := s.repo.GetByOrderNo(ctx, nil, orderNo)
		if getErr == nil && latest.Status == StatusRefunded {
			return nil
		}
		return ErrInvalidStatus
	}
	logger.Info("payment: late payment refunded", "order_no", orderNo, "payment_no", paymentNo)
	return nil
}

func (s *Service) Get(ctx context.Context, userID int64, paymentNo string) (*Payment, error) {
	p, err := s.repo.GetByPaymentNo(ctx, paymentNo)
	if err != nil {
		return nil, err
	}
	info, err := s.orders.GetForPay(ctx, p.OrderNo)
	if err != nil {
		return nil, err
	}
	if info.UserID != userID {
		return nil, ErrNotFound
	}
	return p, nil
}
