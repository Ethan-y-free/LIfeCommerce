package payment

import "context"

const (
	EventSucceeded = "payment.succeeded"
	EventFailed    = "payment.failed"
)

// CreateReq / Result 是与具体渠道无关的支付参数。
type CreateReq struct {
	OrderNo     string
	AmountCents int64
	Subject     string
}

type Result struct {
	PaymentNo string
	PayURL    string
}

// CallbackEvent 是渠道回调解析后的统一事件。
type CallbackEvent struct {
	ID          string
	Type        string
	OrderNo     string
	PaymentNo   string
	AmountCents int64
}

// Provider 抽象支付渠道：新增渠道只需实现这三个方法。
type Provider interface {
	Name() string
	Create(ctx context.Context, req CreateReq) (*Result, error)
	VerifyCallback(body []byte, signature string) (*CallbackEvent, error)
}
