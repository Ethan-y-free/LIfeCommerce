package coupon

import "time"

const (
	TypeFixed   = "fixed"   // 满减：Value 为减免金额（分）
	TypePercent = "percent" // 折扣：Value 为 1-100 的百分比

	StatusOff int8 = 0
	StatusOn  int8 = 1

	UCStatusUnused = "unused"
	UCStatusUsed   = "used"
)

type Coupon struct {
	ID             int64     `gorm:"primaryKey" json:"id"`
	Code           string    `gorm:"size:32;uniqueIndex;not null" json:"code"`
	Name           string    `gorm:"size:64;not null" json:"name"`
	Type           string    `gorm:"size:16;not null" json:"type"`
	Value          int64     `gorm:"not null" json:"value"`
	MinAmountCents int64     `gorm:"not null;default:0" json:"min_amount_cents"`
	Total          int       `gorm:"not null;default:0" json:"total"`
	Used           int       `gorm:"not null;default:0" json:"used"`
	PerUserLimit   int       `gorm:"not null;default:1" json:"per_user_limit"`
	StartAt        time.Time `json:"start_at"`
	EndAt          time.Time `json:"end_at"`
	Status         int8      `gorm:"not null;default:1" json:"status"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (Coupon) TableName() string { return "coupons" }

type UserCoupon struct {
	ID        int64      `gorm:"primaryKey" json:"id"`
	UserID    int64      `gorm:"not null;uniqueIndex:uk_user_coupon,priority:1" json:"user_id"`
	CouponID  int64      `gorm:"not null;uniqueIndex:uk_user_coupon,priority:2" json:"coupon_id"`
	Status    string     `gorm:"size:16;not null;default:unused" json:"status"`
	UsedAt    *time.Time `json:"used_at"`
	CreatedAt time.Time  `json:"created_at"`
}

func (UserCoupon) TableName() string { return "user_coupons" }

// MineItem 是"我的优惠券"的联表视图。
type MineItem struct {
	UserCouponID   int64      `json:"user_coupon_id"`
	CouponID       int64      `json:"coupon_id"`
	Code           string     `json:"code"`
	Name           string     `json:"name"`
	Type           string     `json:"type"`
	Value          int64      `json:"value"`
	MinAmountCents int64      `json:"min_amount_cents"`
	Status         string     `json:"status"`
	StartAt        time.Time  `json:"start_at"`
	EndAt          time.Time  `json:"end_at"`
	UsedAt         *time.Time `json:"used_at,omitempty"`
}

// DiscountFor 计算折扣金额（分），结果不会超过订单金额。
func DiscountFor(c *Coupon, totalCents int64) int64 {
	if c == nil || totalCents <= 0 {
		return 0
	}
	var discount int64
	switch c.Type {
	case TypeFixed:
		discount = c.Value
	case TypePercent:
		discount = totalCents * c.Value / 100
	default:
		return 0
	}
	if discount > totalCents {
		discount = totalCents
	}
	if discount < 0 {
		return 0
	}
	return discount
}
