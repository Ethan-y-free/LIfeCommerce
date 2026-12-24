package payment

import "time"

const (
	ProviderMock = "mock"

	StatusPending  = "pending"
	StatusPaid     = "paid"
	StatusFailed   = "failed"
	StatusRefunded = "refunded"
)

type Payment struct {
	ID          int64      `gorm:"primaryKey" json:"id"`
	PaymentNo   string     `gorm:"column:payment_no;size:40;uniqueIndex;not null" json:"payment_no"`
	OrderNo     string     `gorm:"column:order_no;size:32;uniqueIndex;not null" json:"order_no"`
	Provider    string     `gorm:"size:16;not null" json:"provider"`
	AmountCents int64      `gorm:"column:amount_cents;not null" json:"amount_cents"`
	Status      string     `gorm:"size:16;not null" json:"status"`
	PaidAt      *time.Time `gorm:"column:paid_at" json:"paid_at,omitempty"`
	RefundedAt  *time.Time `gorm:"column:refunded_at" json:"refunded_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (Payment) TableName() string { return "payments" }

// Event 是支付回调的去重记录，(provider, event_id) 唯一索引保证同一条回调只处理一次。
type Event struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Provider  string    `gorm:"size:16;not null;uniqueIndex:uk_provider_event,priority:1" json:"provider"`
	EventID   string    `gorm:"column:event_id;size:64;not null;uniqueIndex:uk_provider_event,priority:2" json:"event_id"`
	OrderNo   string    `gorm:"column:order_no;size:32;not null" json:"order_no"`
	Payload   string    `gorm:"type:text" json:"payload"`
	CreatedAt time.Time `json:"created_at"`
}

func (Event) TableName() string { return "payment_events" }
