package order

import "time"

const (
	StatusPendingPayment = "pending_payment"
	StatusPaid           = "paid"
	StatusShipped        = "shipped"
	StatusCompleted      = "completed"
	StatusCancelled      = "cancelled"
)

// allowedTransitions 是订单状态机的唯一事实来源。
var allowedTransitions = map[string][]string{
	StatusPendingPayment: {StatusPaid, StatusCancelled},
	StatusPaid:           {StatusShipped, StatusCancelled},
	StatusShipped:        {StatusCompleted},
	StatusCompleted:      {},
	StatusCancelled:      {},
}

func ValidStatus(s string) bool {
	_, ok := allowedTransitions[s]
	return ok
}

func (o *Order) CanTransitionTo(next string) bool {
	for _, s := range allowedTransitions[o.Status] {
		if s == next {
			return true
		}
	}
	return false
}

type Order struct {
	ID               int64       `gorm:"primaryKey" json:"id"`
	OrderNo          string      `gorm:"column:order_no;size:32;uniqueIndex;not null" json:"order_no"`
	UserID           int64       `gorm:"column:user_id;not null" json:"user_id"`
	Status           string      `gorm:"size:24;not null" json:"status"`
	TotalAmountCents int64       `gorm:"column:total_amount_cents;not null" json:"total_amount_cents"`
	DiscountCents    int64       `gorm:"column:discount_cents;not null;default:0" json:"discount_cents"`
	PayAmountCents   int64       `gorm:"column:pay_amount_cents;not null" json:"pay_amount_cents"`
	CouponID         *int64      `gorm:"column:coupon_id" json:"coupon_id,omitempty"`
	Remark           string      `gorm:"size:255" json:"remark"`
	IdempotencyKey   *string     `gorm:"column:idempotency_key;size:64" json:"-"`
	ExpiresAt        time.Time   `gorm:"column:expires_at;not null" json:"expires_at"`
	PaidAt           *time.Time  `gorm:"column:paid_at" json:"paid_at,omitempty"`
	CancelledAt      *time.Time  `gorm:"column:cancelled_at" json:"cancelled_at,omitempty"`
	CreatedAt        time.Time   `json:"created_at"`
	UpdatedAt        time.Time   `json:"updated_at"`
	Items            []OrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"`
}

func (Order) TableName() string { return "orders" }

type OrderItem struct {
	ID          int64  `gorm:"primaryKey" json:"id"`
	OrderID     int64  `gorm:"column:order_id;not null" json:"order_id"`
	ProductID   int64  `gorm:"column:product_id;not null" json:"product_id"`
	ProductName string `gorm:"column:product_name;size:128;not null" json:"product_name"`
	PriceCents  int64  `gorm:"column:price_cents;not null" json:"price_cents"`
	Quantity    int    `gorm:"not null" json:"quantity"`
	AmountCents int64  `gorm:"column:amount_cents;not null" json:"amount_cents"`
}

func (OrderItem) TableName() string { return "order_items" }

// PayInfo 是支付模块需要的只读视图，避免 payment 依赖订单内部结构。
type PayInfo struct {
	OrderNo        string
	UserID         int64
	Status         string
	PayAmountCents int64
}
