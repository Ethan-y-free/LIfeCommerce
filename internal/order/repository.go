package order

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

type Repository interface {
	Create(ctx context.Context, tx *gorm.DB, o *Order) error
	GetByNo(ctx context.Context, orderNo string, withItems bool) (*Order, error)
	GetByIdempotencyKey(ctx context.Context, tx *gorm.DB, userID int64, key string) (*Order, error)
	ListByUser(ctx context.Context, userID int64, status string, page, size int) ([]Order, int64, error)

	// Transition 条件更新：只有当前状态等于 from 才会改成 to，返回是否命中。
	Transition(ctx context.Context, tx *gorm.DB, orderNo, from, to string, extra map[string]any) (bool, error)
	// ListExpiredNo 找出待支付且已过期的订单号。
	ListExpiredNo(ctx context.Context, now time.Time, limit int) ([]string, error)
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

func (r *gormRepository) Create(ctx context.Context, tx *gorm.DB, o *Order) error {
	db := r.conn(tx).WithContext(ctx)
	items := o.Items
	if err := db.Omit("Items").Create(o).Error; err != nil {
		return fmt.Errorf("create order: %w", err)
	}
	for i := range items {
		items[i].OrderID = o.ID
	}
	if len(items) > 0 {
		if err := db.Create(&items).Error; err != nil {
			return fmt.Errorf("create order items: %w", err)
		}
	}
	o.Items = items
	return nil
}

func (r *gormRepository) GetByNo(ctx context.Context, orderNo string, withItems bool) (*Order, error) {
	q := r.db.WithContext(ctx)
	if withItems {
		q = q.Preload("Items")
	}
	var o Order
	err := q.Where("order_no = ?", orderNo).First(&o).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get order: %w", err)
	}
	return &o, nil
}

func (r *gormRepository) GetByIdempotencyKey(ctx context.Context, tx *gorm.DB, userID int64, key string) (*Order, error) {
	var o Order
	err := r.conn(tx).WithContext(ctx).Preload("Items").
		Where("user_id = ? AND idempotency_key = ?", userID, key).
		First(&o).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get order by idempotency key: %w", err)
	}
	return &o, nil
}

func (r *gormRepository) ListByUser(ctx context.Context, userID int64, status string, page, size int) ([]Order, int64, error) {
	q := r.db.WithContext(ctx).Model(&Order{}).Where("user_id = ?", userID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count orders: %w", err)
	}
	var rows []Order
	if err := q.Preload("Items").Order("id DESC").
		Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("list orders: %w", err)
	}
	return rows, total, nil
}

func (r *gormRepository) Transition(ctx context.Context, tx *gorm.DB, orderNo, from, to string, extra map[string]any) (bool, error) {
	fields := map[string]any{"status": to}
	for k, v := range extra {
		fields[k] = v
	}
	res := r.conn(tx).WithContext(ctx).Model(&Order{}).
		Where("order_no = ? AND status = ?", orderNo, from).
		Updates(fields)
	if res.Error != nil {
		return false, fmt.Errorf("transition order: %w", res.Error)
	}
	return res.RowsAffected > 0, nil
}

func (r *gormRepository) ListExpiredNo(ctx context.Context, now time.Time, limit int) ([]string, error) {
	var nos []string
	err := r.db.WithContext(ctx).Model(&Order{}).
		Where("status = ? AND expires_at < ?", StatusPendingPayment, now).
		Order("id ASC").Limit(limit).
		Pluck("order_no", &nos).Error
	if err != nil {
		return nil, fmt.Errorf("list expired orders: %w", err)
	}
	return nos, nil
}

func isDuplicateKey(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}
