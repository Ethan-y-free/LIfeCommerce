package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// MockProvider 是本地可用的假支付渠道：创建支付返回 mock 链接，回调用 HMAC-SHA256 验签。
type MockProvider struct {
	secret []byte
}

func NewMockProvider(secret string) *MockProvider {
	return &MockProvider{secret: []byte(secret)}
}

func (m *MockProvider) Name() string { return ProviderMock }

func (m *MockProvider) Create(_ context.Context, req CreateReq) (*Result, error) {
	no := "MOCK-" + req.OrderNo
	return &Result{
		PaymentNo: no,
		PayURL: fmt.Sprintf("mock://pay?order_no=%s&amount_cents=%d&payment_no=%s",
			req.OrderNo, req.AmountCents, no),
	}, nil
}

func (m *MockProvider) Refund(_ context.Context, req RefundReq) (*RefundResult, error) {
	// 渠道退款幂等：退款单号由支付单号派生。
	return &RefundResult{RefundNo: "MOCKREFUND-" + req.PaymentNo}, nil
}

func (m *MockProvider) VerifyCallback(body []byte, signature string) (*CallbackEvent, error) {
	if signature == "" {
		return nil, ErrInvalidSignature
	}
	mac := hmac.New(sha256.New, m.secret)
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(strings.ToLower(strings.TrimSpace(signature))), []byte(expected)) {
		return nil, ErrInvalidSignature
	}

	var payload struct {
		ID          string `json:"id"`
		Type        string `json:"type"`
		OrderNo     string `json:"order_no"`
		PaymentNo   string `json:"payment_no"`
		AmountCents int64  `json:"amount_cents"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("parse callback: %w", err)
	}
	if payload.ID == "" || payload.OrderNo == "" || payload.PaymentNo == "" {
		return nil, fmt.Errorf("callback missing required fields")
	}
	switch payload.Type {
	case EventSucceeded, EventFailed:
	default:
		return nil, fmt.Errorf("unsupported event type %q", payload.Type)
	}
	return &CallbackEvent{
		ID:          payload.ID,
		Type:        payload.Type,
		OrderNo:     payload.OrderNo,
		PaymentNo:   payload.PaymentNo,
		AmountCents: payload.AmountCents,
	}, nil
}

// Sign 供测试与演示脚本复用，生成与 VerifyCallback 匹配的签名。
func (m *MockProvider) Sign(body []byte) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}
