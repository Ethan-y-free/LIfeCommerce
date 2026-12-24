package payment

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/Ethan-y-free/shop-go/internal/order"
	"gorm.io/gorm"
)

var errFake = errors.New("fake error")

type fakePayRepo struct {
	create         func(ctx context.Context, tx *gorm.DB, p *Payment) error
	getByOrderNo   func(ctx context.Context, tx *gorm.DB, orderNo string) (*Payment, error)
	getByPaymentNo func(ctx context.Context, paymentNo string) (*Payment, error)
	updateStatus   func(ctx context.Context, tx *gorm.DB, paymentNo, from, to string, extra map[string]any) (bool, error)
	insertEvent    func(ctx context.Context, tx *gorm.DB, e *Event) error
}

func (f *fakePayRepo) Create(ctx context.Context, tx *gorm.DB, p *Payment) error {
	if f.create != nil {
		return f.create(ctx, tx, p)
	}
	p.ID = 1
	return nil
}

func (f *fakePayRepo) GetByOrderNo(ctx context.Context, tx *gorm.DB, orderNo string) (*Payment, error) {
	if f.getByOrderNo != nil {
		return f.getByOrderNo(ctx, tx, orderNo)
	}
	return nil, ErrNotFound
}

func (f *fakePayRepo) GetByPaymentNo(ctx context.Context, paymentNo string) (*Payment, error) {
	if f.getByPaymentNo != nil {
		return f.getByPaymentNo(ctx, paymentNo)
	}
	return nil, ErrNotFound
}

func (f *fakePayRepo) UpdateStatus(ctx context.Context, tx *gorm.DB, paymentNo, from, to string, extra map[string]any) (bool, error) {
	if f.updateStatus != nil {
		return f.updateStatus(ctx, tx, paymentNo, from, to, extra)
	}
	return true, nil
}

func (f *fakePayRepo) InsertEvent(ctx context.Context, tx *gorm.DB, e *Event) error {
	if f.insertEvent != nil {
		return f.insertEvent(ctx, tx, e)
	}
	return nil
}

type fakeGateway struct {
	info          *order.PayInfo
	getErr        error
	markPaidErr   error
	markPaidCalls []string
}

func (f *fakeGateway) GetForPay(_ context.Context, orderNo string) (*order.PayInfo, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	if f.info == nil {
		return nil, order.ErrNotFound
	}
	cp := *f.info
	return &cp, nil
}

func (f *fakeGateway) MarkPaidTx(_ context.Context, _ *gorm.DB, orderNo string) error {
	f.markPaidCalls = append(f.markPaidCalls, orderNo)
	return f.markPaidErr
}

func newTestPaymentService(repo Repository, gw OrderGateway) (*Service, *MockProvider) {
	p := NewMockProvider("test-secret")
	return NewService(nil, p, repo, gw), p
}

func pendingOrderInfo() *order.PayInfo {
	return &order.PayInfo{OrderNo: "O1", UserID: 7, Status: order.StatusPendingPayment, PayAmountCents: 1000}
}

func TestServiceCreatePayment(t *testing.T) {
	t.Run("new payment", func(t *testing.T) {
		var created *Payment
		repo := &fakePayRepo{create: func(_ context.Context, _ *gorm.DB, p *Payment) error {
			p.ID = 1
			cp := *p
			created = &cp
			return nil
		}}
		gw := &fakeGateway{info: pendingOrderInfo()}
		svc, _ := newTestPaymentService(repo, gw)

		resp, err := svc.Create(context.Background(), 7, "O1")
		if err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		if created == nil || created.PaymentNo != "MOCK-O1" || created.AmountCents != 1000 ||
			created.Status != StatusPending || created.Provider != ProviderMock {
			t.Fatalf("created = %+v", created)
		}
		if resp.PaymentNo != "MOCK-O1" || resp.Status != StatusPending || resp.AmountCents != 1000 || resp.PayURL == "" {
			t.Fatalf("resp = %+v", resp)
		}
	})

	t.Run("existing pending is reused", func(t *testing.T) {
		createCalled := false
		repo := &fakePayRepo{
			getByOrderNo: func(context.Context, *gorm.DB, string) (*Payment, error) {
				return &Payment{PaymentNo: "MOCK-O1", OrderNo: "O1", AmountCents: 1000, Status: StatusPending}, nil
			},
			create: func(context.Context, *gorm.DB, *Payment) error {
				createCalled = true
				return nil
			},
		}
		svc, _ := newTestPaymentService(repo, &fakeGateway{info: pendingOrderInfo()})
		resp, err := svc.Create(context.Background(), 7, "O1")
		if err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		if createCalled {
			t.Fatal("repo.Create should not be called for existing payment")
		}
		if resp.Status != StatusPending || resp.PaymentNo != "MOCK-O1" {
			t.Fatalf("resp = %+v", resp)
		}
	})

	t.Run("existing failed is reset to pending", func(t *testing.T) {
		var from, to string
		repo := &fakePayRepo{
			getByOrderNo: func(context.Context, *gorm.DB, string) (*Payment, error) {
				return &Payment{PaymentNo: "MOCK-O1", OrderNo: "O1", AmountCents: 1000, Status: StatusFailed}, nil
			},
			updateStatus: func(_ context.Context, _ *gorm.DB, _, f, t string, _ map[string]any) (bool, error) {
				from, to = f, t
				return true, nil
			},
		}
		svc, _ := newTestPaymentService(repo, &fakeGateway{info: pendingOrderInfo()})
		resp, err := svc.Create(context.Background(), 7, "O1")
		if err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		if from != StatusFailed || to != StatusPending {
			t.Fatalf("transition = %s -> %s, want failed -> pending", from, to)
		}
		if resp.Status != StatusPending {
			t.Fatalf("resp = %+v", resp)
		}
	})

	t.Run("order not owned", func(t *testing.T) {
		svc, _ := newTestPaymentService(&fakePayRepo{}, &fakeGateway{info: pendingOrderInfo()})
		_, err := svc.Create(context.Background(), 8, "O1")
		if !errors.Is(err, order.ErrNotFound) {
			t.Fatalf("err = %v, want order.ErrNotFound", err)
		}
	})

	t.Run("order not pending", func(t *testing.T) {
		info := pendingOrderInfo()
		info.Status = order.StatusPaid
		svc, _ := newTestPaymentService(&fakePayRepo{}, &fakeGateway{info: info})
		_, err := svc.Create(context.Background(), 7, "O1")
		if !errors.Is(err, ErrInvalidStatus) {
			t.Fatalf("err = %v, want ErrInvalidStatus", err)
		}
	})

	t.Run("invalid amount", func(t *testing.T) {
		info := pendingOrderInfo()
		info.PayAmountCents = 0
		svc, _ := newTestPaymentService(&fakePayRepo{}, &fakeGateway{info: info})
		_, err := svc.Create(context.Background(), 7, "O1")
		if !errors.Is(err, ErrInvalidParam) {
			t.Fatalf("err = %v, want ErrInvalidParam", err)
		}
	})
}

func signedCallback(p *MockProvider, eventID, eventType, orderNo, paymentNo string, amount int64) ([]byte, string) {
	body := []byte(fmt.Sprintf(
		`{"id":%q,"type":%q,"order_no":%q,"payment_no":%q,"amount_cents":%d}`,
		eventID, eventType, orderNo, paymentNo, amount))
	return body, p.Sign(body)
}

func TestServiceHandleCallback(t *testing.T) {
	t.Run("succeeded marks payment and order paid", func(t *testing.T) {
		paymentPaid := false
		repo := &fakePayRepo{
			getByOrderNo: func(context.Context, *gorm.DB, string) (*Payment, error) {
				return &Payment{PaymentNo: "MOCK-O1", OrderNo: "O1", AmountCents: 1000, Status: StatusPending}, nil
			},
			updateStatus: func(_ context.Context, _ *gorm.DB, paymentNo, from, to string, _ map[string]any) (bool, error) {
				if paymentNo != "MOCK-O1" || from != StatusPending || to != StatusPaid {
					t.Errorf("updateStatus got %s %s->%s", paymentNo, from, to)
				}
				paymentPaid = true
				return true, nil
			},
		}
		gw := &fakeGateway{}
		svc, provider := newTestPaymentService(repo, gw)
		body, sig := signedCallback(provider, "evt1", EventSucceeded, "O1", "MOCK-O1", 1000)

		if err := svc.HandleCallback(context.Background(), ProviderMock, body, sig); err != nil {
			t.Fatalf("HandleCallback() error = %v", err)
		}
		if !paymentPaid {
			t.Fatal("payment was not marked paid")
		}
		if len(gw.markPaidCalls) != 1 || gw.markPaidCalls[0] != "O1" {
			t.Fatalf("MarkPaidTx calls = %+v", gw.markPaidCalls)
		}
	})

	t.Run("duplicate event is ignored", func(t *testing.T) {
		updateCalled := false
		repo := &fakePayRepo{
			insertEvent: func(context.Context, *gorm.DB, *Event) error { return ErrDuplicateEvent },
			getByOrderNo: func(context.Context, *gorm.DB, string) (*Payment, error) {
				return &Payment{PaymentNo: "MOCK-O1", OrderNo: "O1", AmountCents: 1000, Status: StatusPaid}, nil
			},
			updateStatus: func(context.Context, *gorm.DB, string, string, string, map[string]any) (bool, error) {
				updateCalled = true
				return true, nil
			},
		}
		gw := &fakeGateway{info: &order.PayInfo{OrderNo: "O1", UserID: 7, Status: order.StatusPaid}}
		svc, provider := newTestPaymentService(repo, gw)
		body, sig := signedCallback(provider, "evt1", EventSucceeded, "O1", "MOCK-O1", 1000)

		if err := svc.HandleCallback(context.Background(), ProviderMock, body, sig); err != nil {
			t.Fatalf("HandleCallback() error = %v", err)
		}
		if updateCalled {
			t.Fatal("UpdateStatus should not be called for duplicate normal event")
		}
		if len(gw.markPaidCalls) != 0 {
			t.Fatal("MarkPaidTx should not be called for duplicate event")
		}
	})

	t.Run("failed event marks payment failed only", func(t *testing.T) {
		var from, to string
		repo := &fakePayRepo{
			getByOrderNo: func(context.Context, *gorm.DB, string) (*Payment, error) {
				return &Payment{PaymentNo: "MOCK-O1", OrderNo: "O1", AmountCents: 1000, Status: StatusPending}, nil
			},
			updateStatus: func(_ context.Context, _ *gorm.DB, _, f, t string, _ map[string]any) (bool, error) {
				from, to = f, t
				return true, nil
			},
		}
		gw := &fakeGateway{}
		svc, provider := newTestPaymentService(repo, gw)
		body, sig := signedCallback(provider, "evt2", EventFailed, "O1", "MOCK-O1", 1000)

		if err := svc.HandleCallback(context.Background(), ProviderMock, body, sig); err != nil {
			t.Fatalf("HandleCallback() error = %v", err)
		}
		if from != StatusPending || to != StatusFailed {
			t.Fatalf("transition = %s -> %s, want pending -> failed", from, to)
		}
		if len(gw.markPaidCalls) != 0 {
			t.Fatal("MarkPaidTx should not be called for failed event")
		}
	})

	t.Run("unsupported provider", func(t *testing.T) {
		svc, _ := newTestPaymentService(&fakePayRepo{}, &fakeGateway{})
		err := svc.HandleCallback(context.Background(), "other", []byte("{}"), "sig")
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("invalid signature", func(t *testing.T) {
		insertCalled := false
		repo := &fakePayRepo{insertEvent: func(context.Context, *gorm.DB, *Event) error {
			insertCalled = true
			return nil
		}}
		svc, provider := newTestPaymentService(repo, &fakeGateway{})
		body, _ := signedCallback(provider, "evt1", EventSucceeded, "O1", "MOCK-O1", 1000)
		err := svc.HandleCallback(context.Background(), ProviderMock, body, "bad-signature")
		if !errors.Is(err, ErrInvalidParam) {
			t.Fatalf("err = %v, want ErrInvalidParam", err)
		}
		if insertCalled {
			t.Fatal("event should not be inserted when signature fails")
		}
	})

	t.Run("payment no mismatch", func(t *testing.T) {
		repo := &fakePayRepo{
			getByOrderNo: func(context.Context, *gorm.DB, string) (*Payment, error) {
				return &Payment{PaymentNo: "MOCK-O1", OrderNo: "O1", AmountCents: 1000, Status: StatusPending}, nil
			},
		}
		svc, provider := newTestPaymentService(repo, &fakeGateway{})
		body, sig := signedCallback(provider, "evt1", EventSucceeded, "O1", "WRONG", 1000)
		err := svc.HandleCallback(context.Background(), ProviderMock, body, sig)
		if !errors.Is(err, ErrInvalidParam) {
			t.Fatalf("err = %v, want ErrInvalidParam", err)
		}
	})

	t.Run("amount mismatch", func(t *testing.T) {
		repo := &fakePayRepo{
			getByOrderNo: func(context.Context, *gorm.DB, string) (*Payment, error) {
				return &Payment{PaymentNo: "MOCK-O1", OrderNo: "O1", AmountCents: 1000, Status: StatusPending}, nil
			},
		}
		svc, provider := newTestPaymentService(repo, &fakeGateway{})
		body, sig := signedCallback(provider, "evt1", EventSucceeded, "O1", "MOCK-O1", 999)
		err := svc.HandleCallback(context.Background(), ProviderMock, body, sig)
		if !errors.Is(err, ErrInvalidParam) {
			t.Fatalf("err = %v, want ErrInvalidParam", err)
		}
	})
}

type recordingProvider struct {
	*MockProvider
	refunds []RefundReq
}

func (p *recordingProvider) Refund(ctx context.Context, req RefundReq) (*RefundResult, error) {
	p.refunds = append(p.refunds, req)
	return p.MockProvider.Refund(ctx, req)
}

type failingRefundProvider struct {
	*MockProvider
	err error
}

func (p *failingRefundProvider) Refund(context.Context, RefundReq) (*RefundResult, error) {
	return nil, p.err
}

func TestServiceHandleCallback_LatePayment(t *testing.T) {
	t.Run("cancelled order triggers automatic refund", func(t *testing.T) {
		var transitions []string
		repo := &fakePayRepo{
			getByOrderNo: func(context.Context, *gorm.DB, string) (*Payment, error) {
				return &Payment{PaymentNo: "MOCK-O1", OrderNo: "O1", AmountCents: 1000, Status: StatusPending}, nil
			},
			updateStatus: func(_ context.Context, _ *gorm.DB, _, from, to string, _ map[string]any) (bool, error) {
				transitions = append(transitions, from+"->"+to)
				return true, nil
			},
		}
		gw := &fakeGateway{markPaidErr: order.ErrOrderCancelled}
		prov := &recordingProvider{MockProvider: NewMockProvider("test-secret")}
		svc := NewService(nil, prov, repo, gw)
		body, sig := signedCallback(prov.MockProvider, "evt-late", EventSucceeded, "O1", "MOCK-O1", 1000)

		if err := svc.HandleCallback(context.Background(), ProviderMock, body, sig); err != nil {
			t.Fatalf("HandleCallback() error = %v", err)
		}
		want := []string{StatusPending + "->" + StatusPaid, StatusPaid + "->" + StatusRefunded}
		if len(transitions) != 2 || transitions[0] != want[0] || transitions[1] != want[1] {
			t.Fatalf("transitions = %v, want %v", transitions, want)
		}
		if len(prov.refunds) != 1 {
			t.Fatalf("refund calls = %+v, want 1", prov.refunds)
		}
		req := prov.refunds[0]
		if req.PaymentNo != "MOCK-O1" || req.OrderNo != "O1" || req.AmountCents != 1000 {
			t.Fatalf("refund req = %+v", req)
		}
		if len(gw.markPaidCalls) != 1 {
			t.Fatalf("MarkPaidTx calls = %+v, want 1", gw.markPaidCalls)
		}
	})

	t.Run("duplicate callback retries unfinished late refund", func(t *testing.T) {
		var transitions []string
		repo := &fakePayRepo{
			insertEvent: func(context.Context, *gorm.DB, *Event) error { return ErrDuplicateEvent },
			getByOrderNo: func(context.Context, *gorm.DB, string) (*Payment, error) {
				return &Payment{PaymentNo: "MOCK-O1", OrderNo: "O1", AmountCents: 1000, Status: StatusPaid}, nil
			},
			updateStatus: func(_ context.Context, _ *gorm.DB, _, from, to string, _ map[string]any) (bool, error) {
				transitions = append(transitions, from+"->"+to)
				return true, nil
			},
		}
		gw := &fakeGateway{info: &order.PayInfo{OrderNo: "O1", UserID: 7, Status: order.StatusCancelled}}
		prov := &recordingProvider{MockProvider: NewMockProvider("test-secret")}
		svc := NewService(nil, prov, repo, gw)
		body, sig := signedCallback(prov.MockProvider, "evt-late", EventSucceeded, "O1", "MOCK-O1", 1000)

		if err := svc.HandleCallback(context.Background(), ProviderMock, body, sig); err != nil {
			t.Fatalf("HandleCallback() error = %v", err)
		}
		if len(transitions) != 1 || transitions[0] != StatusPaid+"->"+StatusRefunded {
			t.Fatalf("transitions = %v, want [paid->refunded]", transitions)
		}
		if len(prov.refunds) != 1 {
			t.Fatalf("refund calls = %+v, want 1", prov.refunds)
		}
	})

	t.Run("refund failure returns error for retry", func(t *testing.T) {
		repo := &fakePayRepo{
			getByOrderNo: func(context.Context, *gorm.DB, string) (*Payment, error) {
				return &Payment{PaymentNo: "MOCK-O1", OrderNo: "O1", AmountCents: 1000, Status: StatusPending}, nil
			},
			updateStatus: func(context.Context, *gorm.DB, string, string, string, map[string]any) (bool, error) {
				return true, nil
			},
		}
		gw := &fakeGateway{markPaidErr: order.ErrOrderCancelled}
		prov := &failingRefundProvider{MockProvider: NewMockProvider("test-secret"), err: errFake}
		svc := NewService(nil, prov, repo, gw)
		body, sig := signedCallback(prov.MockProvider, "evt-late", EventSucceeded, "O1", "MOCK-O1", 1000)

		if err := svc.HandleCallback(context.Background(), ProviderMock, body, sig); !errors.Is(err, errFake) {
			t.Fatalf("err = %v, want %v", err, errFake)
		}
	})
}

func TestServiceRefundByOrderTx(t *testing.T) {
	t.Run("paid becomes refunded", func(t *testing.T) {
		var from, to string
		repo := &fakePayRepo{
			getByOrderNo: func(context.Context, *gorm.DB, string) (*Payment, error) {
				return &Payment{PaymentNo: "MOCK-O1", OrderNo: "O1", Status: StatusPaid}, nil
			},
			updateStatus: func(_ context.Context, _ *gorm.DB, _, f, t string, _ map[string]any) (bool, error) {
				from, to = f, t
				return true, nil
			},
		}
		svc, _ := newTestPaymentService(repo, &fakeGateway{})
		if err := svc.RefundByOrderTx(context.Background(), nil, "O1"); err != nil {
			t.Fatalf("RefundByOrderTx() error = %v", err)
		}
		if from != StatusPaid || to != StatusRefunded {
			t.Fatalf("transition = %s -> %s, want paid -> refunded", from, to)
		}
	})

	t.Run("refunded is idempotent", func(t *testing.T) {
		updateCalled := false
		repo := &fakePayRepo{
			getByOrderNo: func(context.Context, *gorm.DB, string) (*Payment, error) {
				return &Payment{PaymentNo: "MOCK-O1", OrderNo: "O1", Status: StatusRefunded}, nil
			},
			updateStatus: func(context.Context, *gorm.DB, string, string, string, map[string]any) (bool, error) {
				updateCalled = true
				return true, nil
			},
		}
		svc, _ := newTestPaymentService(repo, &fakeGateway{})
		if err := svc.RefundByOrderTx(context.Background(), nil, "O1"); err != nil {
			t.Fatalf("RefundByOrderTx() error = %v", err)
		}
		if updateCalled {
			t.Fatal("UpdateStatus should not be called for refunded payment")
		}
	})

	t.Run("missing payment", func(t *testing.T) {
		svc, _ := newTestPaymentService(&fakePayRepo{}, &fakeGateway{})
		if err := svc.RefundByOrderTx(context.Background(), nil, "O1"); err == nil {
			t.Fatal("missing payment should return error")
		}
	})

	t.Run("unpaid payment cannot refund", func(t *testing.T) {
		repo := &fakePayRepo{
			getByOrderNo: func(context.Context, *gorm.DB, string) (*Payment, error) {
				return &Payment{PaymentNo: "MOCK-O1", OrderNo: "O1", Status: StatusPending}, nil
			},
		}
		svc, _ := newTestPaymentService(repo, &fakeGateway{})
		err := svc.RefundByOrderTx(context.Background(), nil, "O1")
		if !errors.Is(err, ErrInvalidStatus) {
			t.Fatalf("err = %v, want ErrInvalidStatus", err)
		}
	})
}

func TestServiceGetPayment(t *testing.T) {
	repo := &fakePayRepo{
		getByPaymentNo: func(context.Context, string) (*Payment, error) {
			return &Payment{PaymentNo: "MOCK-O1", OrderNo: "O1", Status: StatusPaid}, nil
		},
	}
	gw := &fakeGateway{info: &order.PayInfo{OrderNo: "O1", UserID: 7}}
	svc, _ := newTestPaymentService(repo, gw)

	got, err := svc.Get(context.Background(), 7, "MOCK-O1")
	if err != nil || got.PaymentNo != "MOCK-O1" {
		t.Fatalf("Get() = (%+v, %v)", got, err)
	}
	if _, err := svc.Get(context.Background(), 8, "MOCK-O1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other user err = %v, want ErrNotFound", err)
	}
}
