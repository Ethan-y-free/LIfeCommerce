package product

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// StockRepository 是订单模块依赖的库存能力：在调用方事务内读商品、扣减/回补库存。
type StockRepository interface {
	GetByIDs(ctx context.Context, ids []int64) ([]Product, error)
	DeductStock(ctx context.Context, tx *gorm.DB, id int64, qty int) error
	ReturnStock(ctx context.Context, tx *gorm.DB, id int64, qty int) error
}

// NewStockRepository 复用 gormRepository 的实现，供订单模块注入。
func NewStockRepository(db *gorm.DB) StockRepository {
	return &gormRepository{db: db}
}

func (r *gormRepository) conn(tx *gorm.DB) *gorm.DB {
	if tx != nil {
		return tx
	}
	return r.db
}

// DeductStock 条件更新防超卖：只有上架且 stock >= qty 才会扣减成功。
func (r *gormRepository) DeductStock(ctx context.Context, tx *gorm.DB, id int64, qty int) error {
	if qty <= 0 {
		return fmt.Errorf("%w: quantity must be > 0", ErrInvalidParam)
	}
	res := r.conn(tx).WithContext(ctx).Model(&Product{}).
		Where("id = ? AND status = ? AND stock >= ?", id, StatusOnSale, qty).
		UpdateColumn("stock", gorm.Expr("stock - ?", qty))
	if res.Error != nil {
		return fmt.Errorf("deduct stock: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		var p Product
		err := r.conn(tx).WithContext(ctx).Select("id", "status").First(&p, id).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return fmt.Errorf("check product: %w", err)
		}
		if p.Status != StatusOnSale {
			return ErrNotFound
		}
		return ErrInsufficientStock
	}
	return nil
}

// ReturnStock 回补库存（取消/退款时调用）。
func (r *gormRepository) ReturnStock(ctx context.Context, tx *gorm.DB, id int64, qty int) error {
	if qty <= 0 {
		return fmt.Errorf("%w: quantity must be > 0", ErrInvalidParam)
	}
	res := r.conn(tx).WithContext(ctx).Model(&Product{}).
		Where("id = ?", id).
		UpdateColumn("stock", gorm.Expr("stock + ?", qty))
	if res.Error != nil {
		return fmt.Errorf("return stock: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}
