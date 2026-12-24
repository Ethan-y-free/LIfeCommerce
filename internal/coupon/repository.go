package coupon

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

// Repository 的每个方法都接受 tx 参数：传 nil 用默认连接，传事务句柄则加入调用方事务。
type Repository interface {
	Create(ctx context.Context, tx *gorm.DB, c *Coupon) error
	GetByCode(ctx context.Context, tx *gorm.DB, code string) (*Coupon, error)
	CreateUserCoupon(ctx context.Context, tx *gorm.DB, uc *UserCoupon) error
	GetUserCoupon(ctx context.Context, tx *gorm.DB, userID, couponID int64) (*UserCoupon, error)
	ListMine(ctx context.Context, userID int64) ([]MineItem, error)

	ConsumeQuota(ctx context.Context, tx *gorm.DB, couponID int64) (bool, error)
	RestoreQuota(ctx context.Context, tx *gorm.DB, couponID int64) error
	MarkUsed(ctx context.Context, tx *gorm.DB, userID, couponID int64) (bool, error)
	RestoreUserCoupon(ctx context.Context, tx *gorm.DB, userID, couponID int64) (bool, error)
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

func (r *gormRepository) Create(ctx context.Context, tx *gorm.DB, c *Coupon) error {
	if err := r.conn(tx).WithContext(ctx).Create(c).Error; err != nil {
		if isDuplicateKey(err) {
			return ErrCouponExists
		}
		return fmt.Errorf("create coupon: %w", err)
	}
	return nil
}

func (r *gormRepository) GetByCode(ctx context.Context, tx *gorm.DB, code string) (*Coupon, error) {
	var c Coupon
	err := r.conn(tx).WithContext(ctx).Where("code = ?", code).First(&c).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get coupon by code: %w", err)
	}
	return &c, nil
}

func (r *gormRepository) CreateUserCoupon(ctx context.Context, tx *gorm.DB, uc *UserCoupon) error {
	if err := r.conn(tx).WithContext(ctx).Create(uc).Error; err != nil {
		if isDuplicateKey(err) {
			return ErrAlreadyClaimed
		}
		return fmt.Errorf("create user coupon: %w", err)
	}
	return nil
}

func (r *gormRepository) GetUserCoupon(ctx context.Context, tx *gorm.DB, userID, couponID int64) (*UserCoupon, error) {
	var uc UserCoupon
	err := r.conn(tx).WithContext(ctx).
		Where("user_id = ? AND coupon_id = ?", userID, couponID).First(&uc).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get user coupon: %w", err)
	}
	return &uc, nil
}

func (r *gormRepository) ListMine(ctx context.Context, userID int64) ([]MineItem, error) {
	var rows []MineItem
	err := r.db.WithContext(ctx).
		Table("user_coupons AS uc").
		Select(`uc.id AS user_coupon_id, c.id AS coupon_id, c.code, c.name, c.type, c.value,
		        c.min_amount_cents, uc.status, c.start_at, c.end_at, uc.used_at`).
		Joins("JOIN coupons AS c ON c.id = uc.coupon_id").
		Where("uc.user_id = ?", userID).
		Order("uc.id DESC").
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list user coupons: %w", err)
	}
	return rows, nil
}

func (r *gormRepository) ConsumeQuota(ctx context.Context, tx *gorm.DB, couponID int64) (bool, error) {
	res := r.conn(tx).WithContext(ctx).Model(&Coupon{}).
		Where("id = ? AND used < total AND status = ?", couponID, StatusOn).
		UpdateColumn("used", gorm.Expr("used + 1"))
	if res.Error != nil {
		return false, fmt.Errorf("consume coupon quota: %w", res.Error)
	}
	return res.RowsAffected > 0, nil
}

func (r *gormRepository) RestoreQuota(ctx context.Context, tx *gorm.DB, couponID int64) error {
	res := r.conn(tx).WithContext(ctx).Model(&Coupon{}).
		Where("id = ? AND used > 0", couponID).
		UpdateColumn("used", gorm.Expr("used - 1"))
	if res.Error != nil {
		return fmt.Errorf("restore coupon quota: %w", res.Error)
	}
	return nil
}

func (r *gormRepository) MarkUsed(ctx context.Context, tx *gorm.DB, userID, couponID int64) (bool, error) {
	res := r.conn(tx).WithContext(ctx).Model(&UserCoupon{}).
		Where("user_id = ? AND coupon_id = ? AND status = ?", userID, couponID, UCStatusUnused).
		Updates(map[string]any{"status": UCStatusUsed, "used_at": gorm.Expr("NOW()")})
	if res.Error != nil {
		return false, fmt.Errorf("mark coupon used: %w", res.Error)
	}
	return res.RowsAffected > 0, nil
}

func (r *gormRepository) RestoreUserCoupon(ctx context.Context, tx *gorm.DB, userID, couponID int64) (bool, error) {
	res := r.conn(tx).WithContext(ctx).Model(&UserCoupon{}).
		Where("user_id = ? AND coupon_id = ? AND status = ?", userID, couponID, UCStatusUsed).
		Updates(map[string]any{"status": UCStatusUnused, "used_at": nil})
	if res.Error != nil {
		return false, fmt.Errorf("restore user coupon: %w", res.Error)
	}
	return res.RowsAffected > 0, nil
}

func isDuplicateKey(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}
