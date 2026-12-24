package payment

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

type Repository interface {
	Create(ctx context.Context, tx *gorm.DB, p *Payment) error
	GetByOrderNo(ctx context.Context, tx *gorm.DB, orderNo string) (*Payment, error)
	GetByPaymentNo(ctx context.Context, paymentNo string) (*Payment, error)
	UpdateStatus(ctx context.Context, tx *gorm.DB, paymentNo, from, to string, extra map[string]any) (bool, error)
	InsertEvent(ctx context.Context, tx *gorm.DB, e *Event) error
}

type gormRepository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

func (r *gormRepository) conn(tx *gorm.DB) *gorm.DB {
	if tx != nil {
		return tx
	}
	return r.db
}

func (r *gormRepository) Create(ctx context.Context, tx *gorm.DB, p *Payment) error {
	if err := r.conn(tx).WithContext(ctx).Create(p).Error; err != nil {
		return fmt.Errorf("create payment: %w", err)
	}
	return nil
}

func (r *gormRepository) GetByOrderNo(ctx context.Context, tx *gorm.DB, orderNo string) (*Payment, error) {
	var p Payment
	err := r.conn(tx).WithContext(ctx).Where("order_no = ?", orderNo).First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get payment by order no: %w", err)
	}
	return &p, nil
}

func (r *gormRepository) GetByPaymentNo(ctx context.Context, paymentNo string) (*Payment, error) {
	var p Payment
	err := r.db.WithContext(ctx).Where("payment_no = ?", paymentNo).First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get payment by payment no: %w", err)
	}
	return &p, nil
}

func (r *gormRepository) UpdateStatus(ctx context.Context, tx *gorm.DB, paymentNo, from, to string, extra map[string]any) (bool, error) {
	fields := map[string]any{"status": to}
	for k, v := range extra {
		fields[k] = v
	}
	res := r.conn(tx).WithContext(ctx).Model(&Payment{}).
		Where("payment_no = ? AND status = ?", paymentNo, from).
		Updates(fields)
	if res.Error != nil {
		return false, fmt.Errorf("update payment status: %w", res.Error)
	}
	return res.RowsAffected > 0, nil
}

// InsertEvent 依赖唯一索引去重：重复回调命中 1062 时翻译为 ErrDuplicateEvent。
func (r *gormRepository) InsertEvent(ctx context.Context, tx *gorm.DB, e *Event) error {
	err := r.conn(tx).WithContext(ctx).Create(e).Error
	if err == nil {
		return nil
	}
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 {
		return ErrDuplicateEvent
	}
	return fmt.Errorf("insert payment event: %w", err)
}
