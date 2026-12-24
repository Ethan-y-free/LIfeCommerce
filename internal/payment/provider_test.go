package payment

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestMockProviderCreate(t *testing.T) {
	p := NewMockProvider("secret")
	if p.Name() != ProviderMock {
		t.Fatalf("Name() = %q, want %q", p.Name(), ProviderMock)
	}
	res, err := p.Create(context.Background(), CreateReq{OrderNo: "O1", AmountCents: 1000})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if res.PaymentNo != "MOCK-O1" {
		t.Fatalf("PaymentNo = %q, want MOCK-O1", res.PaymentNo)
	}
	if !strings.Contains(res.PayURL, "order_no=O1") || !strings.Contains(res.PayURL, "amount_cents=1000") {
		t.Fatalf("PayURL = %q", res.PayURL)
	}
}

func TestMockProviderVerifyCallback(t *testing.T) {
	p := NewMockProvider("secret")
	body := []byte(`{"id":"evt1","type":"payment.succeeded","order_no":"O1","payment_no":"MOCK-O1","amount_cents":1000}`)
	sig := p.Sign(body)

	ev, err := p.VerifyCallback(body, sig)
	if err != nil {
		t.Fatalf("VerifyCallback() error = %v", err)
	}
	if ev.ID != "evt1" || ev.Type != EventSucceeded || ev.OrderNo != "O1" || ev.PaymentNo != "MOCK-O1" || ev.AmountCents != 1000 {
		t.Fatalf("event = %+v", ev)
	}

	// 签名大小写不敏感
	if _, err := p.VerifyCallback(body, strings.ToUpper(sig)); err != nil {
		t.Fatalf("VerifyCallback(uppercase sig) error = %v", err)
	}

	if _, err := p.VerifyCallback(body, "bad"); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("bad signature err = %v, want ErrInvalidSignature", err)
	}
	if _, err := p.VerifyCallback(body, ""); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("empty signature err = %v, want ErrInvalidSignature", err)
	}

	badBody := []byte(`not-json`)
	if _, err := p.VerifyCallback(badBody, p.Sign(badBody)); err == nil {
		t.Fatal("invalid JSON should fail")
	}

	missing := []byte(`{"type":"payment.succeeded"}`)
	if _, err := p.VerifyCallback(missing, p.Sign(missing)); err == nil {
		t.Fatal("missing fields should fail")
	}

	unsupported := []byte(`{"id":"e","type":"other","order_no":"O1","payment_no":"P1","amount_cents":1}`)
	if _, err := p.VerifyCallback(unsupported, p.Sign(unsupported)); err == nil {
		t.Fatal("unsupported event type should fail")
	}
}

func TestMockProviderRefund(t *testing.T) {
	p := NewMockProvider("secret")
	res, err := p.Refund(context.Background(), RefundReq{PaymentNo: "MOCK-O1", OrderNo: "O1", AmountCents: 1000})
	if err != nil {
		t.Fatalf("Refund() error = %v", err)
	}
	if res.RefundNo != "MOCKREFUND-MOCK-O1" {
		t.Fatalf("RefundNo = %q, want MOCKREFUND-MOCK-O1", res.RefundNo)
	}
}
