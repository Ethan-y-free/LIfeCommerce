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

type RefundReq struct {
	PaymentNo   string
	OrderNo     string
	AmountCents int64
}

type RefundResult struct {
	RefundNo string
}

// CallbackEvent 是渠道回调解析后的统一事件。
type CallbackEvent struct {
	ID          string
	Type        string
	OrderNo     string
	PaymentNo   string
	AmountCents int64
}

// Provider 抽象支付渠道：新增渠道只需实现这几个方法。
type Provider interface {
	Name() string
	Create(ctx context.Context, req CreateReq) (*Result, error)
	Refund(ctx context.Context, req RefundReq) (*RefundResult, error)
	VerifyCallback(body []byte, signature string) (*CallbackEvent, error)
}
