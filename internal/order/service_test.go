package order

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Ethan-y-free/shop-go/internal/coupon"
	"github.com/Ethan-y-free/shop-go/internal/product"
	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

var errFake = errors.New("fake error")

type fakeOrderRepo struct {
	create     func(ctx context.Context, tx *gorm.DB, o *Order) error
	getByNo    func(ctx context.Context, orderNo string, withItems bool) (*Order, error)
	getByIdem  func(ctx context.Context, tx *gorm.DB, userID int64, key string) (*Order, error)
	listByUser func(ctx context.Context, userID int64, status string, page, size int) ([]Order, int64, error)
	transition func(ctx context.Context, tx *gorm.DB, orderNo, from, to string, extra map[string]any) (bool, error)
	listExpire func(ctx context.Context, now time.Time, limit int) ([]string, error)
}

func (f *fakeOrderRepo) Create(ctx context.Context, tx *gorm.DB, o *Order) error {
	if f.create != nil {
		return f.create(ctx, tx, o)
	}
	o.ID = 1
	return nil
}

func (f *fakeOrderRepo) GetByNo(ctx context.Context, orderNo string, withItems bool) (*Order, error) {
	if f.getByNo != nil {
		return f.getByNo(ctx, orderNo, withItems)
	}
	return nil, ErrNotFound
}

func (f *fakeOrderRepo) GetByIdempotencyKey(ctx context.Context, tx *gorm.DB, userID int64, key string) (*Order, error) {
	if f.getByIdem != nil {
		return f.getByIdem(ctx, tx, userID, key)
	}
	return nil, ErrNotFound
}

func (f *fakeOrderRepo) ListByUser(ctx context.Context, userID int64, status string, page, size int) ([]Order, int64, error) {
	if f.listByUser != nil {
		return f.listByUser(ctx, userID, status, page, size)
	}
	return nil, 0, nil
}

func (f *fakeOrderRepo) Transition(ctx context.Context, tx *gorm.DB, orderNo, from, to string, extra map[string]any) (bool, error) {
	if f.transition != nil {
		return f.transition(ctx, tx, orderNo, from, to, extra)
	}
	return true, nil
}

func (f *fakeOrderRepo) ListExpiredNo(ctx context.Context, now time.Time, limit int) ([]string, error) {
	if f.listExpire != nil {
		return f.listExpire(ctx, now, limit)
	}
	return nil, nil
}

type stockCall struct {
	id  int64
	qty int
}

type fakeStock struct {
	products    map[int64]product.Product
	deductCalls []stockCall
	returnCalls []stockCall
	getErr      error
	deductErr   error
	returnErr   error
}

func (f *fakeStock) GetByIDs(_ context.Context, ids []int64) ([]product.Product, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	out := make([]product.Product, 0, len(ids))
	for _, id := range ids {
		if p, ok := f.products[id]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f *fakeStock) DeductStock(_ context.Context, _ *gorm.DB, id int64, qty int) error {
	f.deductCalls = append(f.deductCalls, stockCall{id: id, qty: qty})
	return f.deductErr
}

func (f *fakeStock) ReturnStock(_ context.Context, _ *gorm.DB, id int64, qty int) error {
	f.returnCalls = append(f.returnCalls, stockCall{id: id, qty: qty})
	return f.returnErr
}

type lockCall struct {
	userID int64
	code   string
	total  int64
}

type releaseCall struct {
	userID   int64
	couponID int64
}

type fakeCouponSvc struct {
	lockCalls    []lockCall
	releaseCalls []releaseCall
	lockFunc     func(userID int64, code string, total int64) (int64, int64, error)
	releaseErr   error
}

func (f *fakeCouponSvc) LockForOrder(_ context.Context, _ *gorm.DB, userID int64, code string, totalCents int64) (int64, int64, error) {
	f.lockCalls = append(f.lockCalls, lockCall{userID: userID, code: code, total: totalCents})
	if f.lockFunc != nil {
		return f.lockFunc(userID, code, totalCents)
	}
	return 1, 0, nil
}

func (f *fakeCouponSvc) ReleaseForOrder(_ context.Context, _ *gorm.DB, userID, couponID int64) error {
	f.releaseCalls = append(f.releaseCalls, releaseCall{userID: userID, couponID: couponID})
	return f.releaseErr
}

type fakeRefunder struct {
	calls []string
	err   error
}

func (f *fakeRefunder) RefundByOrderTx(_ context.Context, _ *gorm.DB, orderNo string) error {
	f.calls = append(f.calls, orderNo)
	return f.err
}

func testProduct(id, price int64, stock int, status int8) product.Product {
	return product.Product{ID: id, Name: "商品", PriceCents: price, Stock: stock, Status: status}
}

func newTestOrderService(repo Repository, stock StockRepository, coupons CouponService) *Service {
	return NewService(nil, repo, stock, coupons, time.Minute)
}

func TestServiceCreate_OK(t *testing.T) {
	stock := &fakeStock{products: map[int64]product.Product{
		1: testProduct(1, 1000, 10, product.StatusOnSale),
		2: testProduct(2, 250, 5, product.StatusOnSale),
	}}
	var created *Order
	repo := &fakeOrderRepo{create: func(_ context.Context, _ *gorm.DB, o *Order) error {
		o.ID = 99
		cp := *o
		cp.Items = append([]OrderItem(nil), o.Items...)
		created = &cp
		return nil
	}}
	coupons := &fakeCouponSvc{}
	svc := newTestOrderService(repo, stock, coupons)

	req := &CreateOrderReq{
		Items: []CreateItemReq{
			{ProductID: 2, Quantity: 3},
			{ProductID: 1, Quantity: 2},
			{ProductID: 1, Quantity: 1},
		},
		Remark: "  hurry  ",
	}
	resp, err := svc.Create(context.Background(), 7, req, "key-1")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if len(stock.deductCalls) != 2 ||
		stock.deductCalls[0] != (stockCall{id: 1, qty: 3}) ||
		stock.deductCalls[1] != (stockCall{id: 2, qty: 3}) {
		t.Fatalf("deduct calls = %+v, want sorted [1:3, 2:3]", stock.deductCalls)
	}
	if len(coupons.lockCalls) != 0 {
		t.Fatalf("coupon LockForOrder should not be called, got %+v", coupons.lockCalls)
	}
	if created == nil {
		t.Fatal("order was not created")
	}
	if created.Status != StatusPendingPayment || created.TotalAmountCents != 3750 ||
		created.DiscountCents != 0 || created.PayAmountCents != 3750 {
		t.Fatalf("created = %+v", created)
	}
	if created.Remark != "hurry" {
		t.Errorf("Remark = %q, want trimmed", created.Remark)
	}
	if created.IdempotencyKey == nil || *created.IdempotencyKey != "key-1" {
		t.Errorf("IdempotencyKey = %v, want key-1", created.IdempotencyKey)
	}
	if created.OrderNo == "" || !created.ExpiresAt.After(time.Now()) {
		t.Errorf("order no / expires invalid: %+v", created)
	}
	if len(created.Items) != 2 || created.Items[0].ProductID != 1 || created.Items[0].Quantity != 3 ||
		created.Items[0].AmountCents != 3000 || created.Items[1].ProductID != 2 || created.Items[1].AmountCents != 750 {
		t.Fatalf("created items = %+v", created.Items)
	}
	if resp.OrderNo != created.OrderNo || resp.Status != StatusPendingPayment {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestServiceCreate_WithCoupon(t *testing.T) {
	stock := &fakeStock{products: map[int64]product.Product{
		1: testProduct(1, 5000, 10, product.StatusOnSale),
	}}
	repo := &fakeOrderRepo{}
	coupons := &fakeCouponSvc{lockFunc: func(userID int64, code string, total int64) (int64, int64, error) {
		if code != "SAVE10" || total != 5000 {
			t.Errorf("LockForOrder got code=%q total=%d", code, total)
		}
		return 5, 1000, nil
	}}
	svc := newTestOrderService(repo, stock, coupons)

	resp, err := svc.Create(context.Background(), 7, &CreateOrderReq{
		Items:      []CreateItemReq{{ProductID: 1, Quantity: 1}},
		CouponCode: " SAVE10 ",
	}, "")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if resp.DiscountCents != 1000 || resp.PayAmountCents != 4000 {
		t.Fatalf("resp = %+v", resp)
	}
	if resp.CouponID == nil || *resp.CouponID != 5 {
		t.Fatalf("CouponID = %v, want 5", resp.CouponID)
	}
	if len(coupons.lockCalls) != 1 {
		t.Fatalf("lock calls = %+v", coupons.lockCalls)
	}
}

func TestServiceCreate_IdempotentReplay(t *testing.T) {
	existing := &Order{OrderNo: "EXIST-1", UserID: 7, Status: StatusPendingPayment, PayAmountCents: 100}
	deduct := &fakeStock{}
	createCalled := false
	repo := &fakeOrderRepo{
		getByIdem: func(context.Context, *gorm.DB, int64, string) (*Order, error) {
			return existing, nil
		},
		create: func(context.Context, *gorm.DB, *Order) error {
			createCalled = true
			return nil
		},
	}
	svc := newTestOrderService(repo, deduct, &fakeCouponSvc{})

	resp, err := svc.Create(context.Background(), 7, &CreateOrderReq{
		Items: []CreateItemReq{{ProductID: 1, Quantity: 1}},
	}, "same-key")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if resp.OrderNo != "EXIST-1" {
		t.Fatalf("resp = %+v, want existing order", resp)
	}
	if createCalled || len(deduct.deductCalls) != 0 {
		t.Fatal("replay should not deduct stock or create a new order")
	}
}

func TestServiceCreate_ConcurrentDuplicateReturnsExisting(t *testing.T) {
	existing := &Order{OrderNo: "WINNER", UserID: 7, Status: StatusPendingPayment, PayAmountCents: 100}
	stock := &fakeStock{products: map[int64]product.Product{
		1: testProduct(1, 100, 10, product.StatusOnSale),
	}}
	idemCalls := 0
	repo := &fakeOrderRepo{
		getByIdem: func(context.Context, *gorm.DB, int64, string) (*Order, error) {
			idemCalls++
			if idemCalls == 1 {
				return nil, ErrNotFound
			}
			return existing, nil
		},
		create: func(context.Context, *gorm.DB, *Order) error {
			return &mysql.MySQLError{Number: 1062, Message: "Duplicate entry"}
		},
	}
	svc := newTestOrderService(repo, stock, &fakeCouponSvc{})

	resp, err := svc.Create(context.Background(), 7, &CreateOrderReq{
		Items: []CreateItemReq{{ProductID: 1, Quantity: 1}},
	}, "race-key")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if resp.OrderNo != "WINNER" {
		t.Fatalf("resp = %+v, want existing winner order", resp)
	}
	if idemCalls != 2 {
		t.Fatalf("GetByIdempotencyKey calls = %d, want 2", idemCalls)
	}
}

func TestServiceCreate_Validation(t *testing.T) {
	stock := &fakeStock{products: map[int64]product.Product{
		1: testProduct(1, 100, 10, product.StatusOnSale),
		2: testProduct(2, 100, 10, product.StatusOffSale),
	}}

	tests := []struct {
		name    string
		items   []CreateItemReq
		key     string
		wantErr error
	}{
		{name: "empty items", items: nil, wantErr: ErrInvalidParam},
		{name: "too many items", items: make([]CreateItemReq, 21), wantErr: ErrInvalidParam},
		{name: "zero quantity", items: []CreateItemReq{{ProductID: 1, Quantity: 0}}, wantErr: ErrInvalidParam},
		{name: "quantity over 99", items: []CreateItemReq{{ProductID: 1, Quantity: 100}}, wantErr: ErrInvalidParam},
		{name: "merged quantity over 99", items: []CreateItemReq{{ProductID: 1, Quantity: 60}, {ProductID: 1, Quantity: 40}}, wantErr: ErrInvalidParam},
		{name: "product missing", items: []CreateItemReq{{ProductID: 99, Quantity: 1}}, wantErr: ErrNotFound},
		{name: "product off sale", items: []CreateItemReq{{ProductID: 2, Quantity: 1}}, wantErr: ErrInvalidParam},
		{name: "insufficient stock", items: []CreateItemReq{{ProductID: 1, Quantity: 11}}, wantErr: ErrInsufficientStock},
		{name: "idempotency key too long", items: []CreateItemReq{{ProductID: 1, Quantity: 1}}, key: string(make([]byte, 65)), wantErr: ErrInvalidParam},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newTestOrderService(&fakeOrderRepo{}, stock, &fakeCouponSvc{})
			_, err := svc.Create(context.Background(), 7, &CreateOrderReq{Items: tt.items}, tt.key)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}

	t.Run("deduct stock fails due to concurrency", func(t *testing.T) {
		failStock := &fakeStock{
			products:  map[int64]product.Product{1: testProduct(1, 100, 10, product.StatusOnSale)},
			deductErr: product.ErrInsufficientStock,
		}
		created := false
		repo := &fakeOrderRepo{create: func(context.Context, *gorm.DB, *Order) error {
			created = true
			return nil
		}}
		svc := newTestOrderService(repo, failStock, &fakeCouponSvc{})
		_, err := svc.Create(context.Background(), 7, &CreateOrderReq{
			Items: []CreateItemReq{{ProductID: 1, Quantity: 1}},
		}, "")
		if !errors.Is(err, ErrInsufficientStock) {
			t.Fatalf("err = %v, want %v", err, ErrInsufficientStock)
		}
		if created {
			t.Fatal("order should not be created when deduction fails")
		}
	})

	t.Run("coupon unavailable", func(t *testing.T) {
		stockOK := &fakeStock{products: map[int64]product.Product{1: testProduct(1, 100, 10, product.StatusOnSale)}}
		coupons := &fakeCouponSvc{lockFunc: func(int64, string, int64) (int64, int64, error) {
			return 0, 0, coupon.ErrUnavailable
		}}
		created := false
		repo := &fakeOrderRepo{create: func(context.Context, *gorm.DB, *Order) error {
			created = true
			return nil
		}}
		svc := newTestOrderService(repo, stockOK, coupons)
		_, err := svc.Create(context.Background(), 7, &CreateOrderReq{
			Items:      []CreateItemReq{{ProductID: 1, Quantity: 1}},
			CouponCode: "BAD",
		}, "")
		if !errors.Is(err, ErrCouponUnavailable) {
			t.Fatalf("err = %v, want %v", err, ErrCouponUnavailable)
		}
		if created {
			t.Fatal("order should not be created when coupon fails")
		}
	})
}

func TestServiceGetAndList(t *testing.T) {
	o := &Order{OrderNo: "O1", UserID: 7, Status: StatusPaid, Items: []OrderItem{{ProductID: 1, Quantity: 2}}}
	repo := &fakeOrderRepo{
		getByNo: func(_ context.Context, orderNo string, _ bool) (*Order, error) {
			if orderNo != "O1" {
				return nil, ErrNotFound
			}
			cp := *o
			cp.Items = append([]OrderItem(nil), o.Items...)
			return &cp, nil
		},
		listByUser: func(_ context.Context, userID int64, status string, page, size int) ([]Order, int64, error) {
			return []Order{*o}, 1, nil
		},
	}
	svc := newTestOrderService(repo, &fakeStock{}, &fakeCouponSvc{})

	got, err := svc.Get(context.Background(), 7, "O1")
	if err != nil || got.OrderNo != "O1" {
		t.Fatalf("Get() = (%+v, %v)", got, err)
	}
	if _, err := svc.Get(context.Background(), 8, "O1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other user Get err = %v, want ErrNotFound", err)
	}

	list, err := svc.List(context.Background(), 7, &ListOrdersReq{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if list.Page != 1 || list.PageSize != 20 || list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("list = %+v", list)
	}

	if _, err := svc.List(context.Background(), 7, &ListOrdersReq{Status: "bogus"}); !errors.Is(err, ErrInvalidParam) {
		t.Fatalf("invalid status err = %v, want ErrInvalidParam", err)
	}
}

func newStatefulOrderRepo(o *Order) (*fakeOrderRepo, *Order) {
	state := *o
	state.Items = append([]OrderItem(nil), o.Items...)
	repo := &fakeOrderRepo{
		getByNo: func(_ context.Context, orderNo string, _ bool) (*Order, error) {
			if orderNo != state.OrderNo {
				return nil, ErrNotFound
			}
			cp := state
			cp.Items = append([]OrderItem(nil), state.Items...)
			return &cp, nil
		},
		transition: func(_ context.Context, _ *gorm.DB, orderNo, from, to string, _ map[string]any) (bool, error) {
			if state.OrderNo != orderNo || state.Status != from {
				return false, nil
			}
			state.Status = to
			return true, nil
		},
	}
	return repo, &state
}

func TestServiceCancel(t *testing.T) {
	t.Run("pending order cancelled restores stock and coupon", func(t *testing.T) {
		cid := int64(5)
		base := &Order{
			OrderNo: "O1", UserID: 7, Status: StatusPendingPayment, CouponID: &cid,
			Items: []OrderItem{{ProductID: 1, Quantity: 2}, {ProductID: 2, Quantity: 1}},
		}
		repo, state := newStatefulOrderRepo(base)
		stock := &fakeStock{}
		coupons := &fakeCouponSvc{}
		svc := newTestOrderService(repo, stock, coupons)

		resp, err := svc.Cancel(context.Background(), 7, "O1")
		if err != nil {
			t.Fatalf("Cancel() error = %v", err)
		}
		if resp.Status != StatusCancelled || state.Status != StatusCancelled {
			t.Fatalf("status = %q, state = %q, want cancelled", resp.Status, state.Status)
		}
		if len(stock.returnCalls) != 2 ||
			stock.returnCalls[0] != (stockCall{id: 1, qty: 2}) ||
			stock.returnCalls[1] != (stockCall{id: 2, qty: 1}) {
			t.Fatalf("return calls = %+v", stock.returnCalls)
		}
		if len(coupons.releaseCalls) != 1 || coupons.releaseCalls[0] != (releaseCall{userID: 7, couponID: 5}) {
			t.Fatalf("release calls = %+v", coupons.releaseCalls)
		}
	})

	t.Run("already cancelled is idempotent", func(t *testing.T) {
		base := &Order{OrderNo: "O1", UserID: 7, Status: StatusCancelled}
		repo, _ := newStatefulOrderRepo(base)
		stock := &fakeStock{}
		svc := newTestOrderService(repo, stock, &fakeCouponSvc{})
		resp, err := svc.Cancel(context.Background(), 7, "O1")
		if err != nil || resp.Status != StatusCancelled {
			t.Fatalf("Cancel() = (%+v, %v)", resp, err)
		}
		if len(stock.returnCalls) != 0 {
			t.Fatal("stock should not be returned twice")
		}
	})

	t.Run("paid order cannot be cancelled by user", func(t *testing.T) {
		base := &Order{OrderNo: "O1", UserID: 7, Status: StatusPaid}
		repo, _ := newStatefulOrderRepo(base)
		_, err := newTestOrderService(repo, &fakeStock{}, &fakeCouponSvc{}).Cancel(context.Background(), 7, "O1")
		if !errors.Is(err, ErrInvalidStatus) {
			t.Fatalf("err = %v, want ErrInvalidStatus", err)
		}
	})

	t.Run("other user gets not found", func(t *testing.T) {
		base := &Order{OrderNo: "O1", UserID: 7, Status: StatusPendingPayment}
		repo, _ := newStatefulOrderRepo(base)
		_, err := newTestOrderService(repo, &fakeStock{}, &fakeCouponSvc{}).Cancel(context.Background(), 8, "O1")
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})
}

func TestServiceAdminUpdateStatus(t *testing.T) {
	t.Run("paid to shipped", func(t *testing.T) {
		base := &Order{OrderNo: "O1", UserID: 7, Status: StatusPaid}
		repo, state := newStatefulOrderRepo(base)
		resp, err := newTestOrderService(repo, &fakeStock{}, &fakeCouponSvc{}).
			AdminUpdateStatus(context.Background(), "O1", StatusShipped)
		if err != nil {
			t.Fatalf("AdminUpdateStatus() error = %v", err)
		}
		if resp.Status != StatusShipped || state.Status != StatusShipped {
			t.Fatalf("resp = %+v, state = %q", resp, state.Status)
		}
	})

	t.Run("paid to cancelled refunds payment", func(t *testing.T) {
		base := &Order{
			OrderNo: "O1", UserID: 7, Status: StatusPaid,
			Items: []OrderItem{{ProductID: 1, Quantity: 2}},
		}
		repo, state := newStatefulOrderRepo(base)
		stock := &fakeStock{}
		refunder := &fakeRefunder{}
		svc := newTestOrderService(repo, stock, &fakeCouponSvc{})
		svc.SetPaymentRefunder(refunder)

		resp, err := svc.AdminUpdateStatus(context.Background(), "O1", StatusCancelled)
		if err != nil {
			t.Fatalf("AdminUpdateStatus() error = %v", err)
		}
		if resp.Status != StatusCancelled || state.Status != StatusCancelled {
			t.Fatalf("resp = %+v, state = %q", resp, state.Status)
		}
		if len(stock.returnCalls) != 1 || stock.returnCalls[0] != (stockCall{id: 1, qty: 2}) {
			t.Fatalf("return calls = %+v", stock.returnCalls)
		}
		if len(refunder.calls) != 1 || refunder.calls[0] != "O1" {
			t.Fatalf("refund calls = %+v", refunder.calls)
		}
	})

	t.Run("invalid next status", func(t *testing.T) {
		base := &Order{OrderNo: "O1", UserID: 7, Status: StatusPaid}
		repo, _ := newStatefulOrderRepo(base)
		_, err := newTestOrderService(repo, &fakeStock{}, &fakeCouponSvc{}).
			AdminUpdateStatus(context.Background(), "O1", "bogus")
		if !errors.Is(err, ErrInvalidParam) {
			t.Fatalf("err = %v, want ErrInvalidParam", err)
		}
	})

	t.Run("invalid transition", func(t *testing.T) {
		base := &Order{OrderNo: "O1", UserID: 7, Status: StatusCompleted}
		repo, _ := newStatefulOrderRepo(base)
		_, err := newTestOrderService(repo, &fakeStock{}, &fakeCouponSvc{}).
			AdminUpdateStatus(context.Background(), "O1", StatusPaid)
		if !errors.Is(err, ErrInvalidStatus) {
			t.Fatalf("err = %v, want ErrInvalidStatus", err)
		}
	})
}

func TestServiceMarkPaidTxAndGetForPay(t *testing.T) {
	t.Run("transition succeeds", func(t *testing.T) {
		var from, to string
		repo := &fakeOrderRepo{transition: func(_ context.Context, _ *gorm.DB, _, f, tt string, _ map[string]any) (bool, error) {
			from, to = f, tt
			return true, nil
		}}
		err := newTestOrderService(repo, &fakeStock{}, &fakeCouponSvc{}).MarkPaidTx(context.Background(), nil, "O1")
		if err != nil {
			t.Fatalf("MarkPaidTx() error = %v", err)
		}
		if from != StatusPendingPayment || to != StatusPaid {
			t.Fatalf("transition = %s -> %s", from, to)
		}
	})

	t.Run("already paid is idempotent", func(t *testing.T) {
		repo := &fakeOrderRepo{
			transition: func(context.Context, *gorm.DB, string, string, string, map[string]any) (bool, error) {
				return false, nil
			},
			getByNo: func(context.Context, string, bool) (*Order, error) {
				return &Order{OrderNo: "O1", Status: StatusPaid}, nil
			},
		}
		if err := newTestOrderService(repo, &fakeStock{}, &fakeCouponSvc{}).MarkPaidTx(context.Background(), nil, "O1"); err != nil {
			t.Fatalf("MarkPaidTx() error = %v", err)
		}
	})

	t.Run("cancelled order cannot be paid", func(t *testing.T) {
		repo := &fakeOrderRepo{
			transition: func(context.Context, *gorm.DB, string, string, string, map[string]any) (bool, error) {
				return false, nil
			},
			getByNo: func(context.Context, string, bool) (*Order, error) {
				return &Order{OrderNo: "O1", Status: StatusCancelled}, nil
			},
		}
		err := newTestOrderService(repo, &fakeStock{}, &fakeCouponSvc{}).MarkPaidTx(context.Background(), nil, "O1")
		if !errors.Is(err, ErrOrderCancelled) {
			t.Fatalf("err = %v, want ErrOrderCancelled", err)
		}
	})

	t.Run("GetForPay returns info", func(t *testing.T) {
		repo := &fakeOrderRepo{getByNo: func(context.Context, string, bool) (*Order, error) {
			return &Order{OrderNo: "O1", UserID: 7, Status: StatusPendingPayment, PayAmountCents: 999}, nil
		}}
		info, err := newTestOrderService(repo, &fakeStock{}, &fakeCouponSvc{}).GetForPay(context.Background(), "O1")
		if err != nil {
			t.Fatalf("GetForPay() error = %v", err)
		}
		if info.OrderNo != "O1" || info.UserID != 7 || info.PayAmountCents != 999 {
			t.Fatalf("info = %+v", info)
		}
	})
}

type fakeInvalidator struct {
	calls [][]int64
}

func (f *fakeInvalidator) InvalidateProducts(_ context.Context, ids ...int64) {
	f.calls = append(f.calls, append([]int64(nil), ids...))
}

func TestServiceInvalidatesProductCache(t *testing.T) {
	stock := &fakeStock{products: map[int64]product.Product{
		1: testProduct(1, 100, 10, product.StatusOnSale),
		2: testProduct(2, 100, 10, product.StatusOnSale),
	}}
	inv := &fakeInvalidator{}
	svc := newTestOrderService(&fakeOrderRepo{}, stock, &fakeCouponSvc{})
	svc.SetProductCacheInvalidator(inv)

	_, err := svc.Create(context.Background(), 7, &CreateOrderReq{
		Items: []CreateItemReq{{ProductID: 2, Quantity: 1}, {ProductID: 1, Quantity: 1}},
	}, "")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if len(inv.calls) != 1 || len(inv.calls[0]) != 2 || inv.calls[0][0] != 1 || inv.calls[0][1] != 2 {
		t.Fatalf("invalidate calls = %+v, want one call with sorted ids [1 2]", inv.calls)
	}

	base := &Order{
		OrderNo: "O1", UserID: 7, Status: StatusPendingPayment,
		Items: []OrderItem{{ProductID: 2, Quantity: 1}},
	}
	repo, _ := newStatefulOrderRepo(base)
	cancelSvc := newTestOrderService(repo, &fakeStock{}, &fakeCouponSvc{})
	cancelInv := &fakeInvalidator{}
	cancelSvc.SetProductCacheInvalidator(cancelInv)
	if _, err := cancelSvc.Cancel(context.Background(), 7, "O1"); err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	if len(cancelInv.calls) != 1 || len(cancelInv.calls[0]) != 1 || cancelInv.calls[0][0] != 2 {
		t.Fatalf("cancel invalidate calls = %+v, want one call with [2]", cancelInv.calls)
	}
}

func TestServiceCancelExpired(t *testing.T) {
	now := time.Now()
	base := &Order{OrderNo: "O1", UserID: 7, Status: StatusPendingPayment}
	repo, _ := newStatefulOrderRepo(base)
	repo.listExpire = func(context.Context, time.Time, int) ([]string, error) {
		return []string{"O1", "MISSING"}, nil
	}
	stock := &fakeStock{}
	n, err := newTestOrderService(repo, stock, &fakeCouponSvc{}).CancelExpired(context.Background(), 10)
	if err != nil {
		t.Fatalf("CancelExpired() error = %v", err)
	}
	if n != 1 {
		t.Fatalf("cancelled = %d, want 1", n)
	}
	if len(stock.returnCalls) != 0 {
		t.Fatalf("return calls = %+v", stock.returnCalls)
	}
	_ = now
}
