package coupon

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"
)

var errFake = errors.New("fake error")

type fakeCouponRepo struct {
	create            func(ctx context.Context, tx *gorm.DB, c *Coupon) error
	getByCode         func(ctx context.Context, tx *gorm.DB, code string) (*Coupon, error)
	createUserCoupon  func(ctx context.Context, tx *gorm.DB, uc *UserCoupon) error
	getUserCoupon     func(ctx context.Context, tx *gorm.DB, userID, couponID int64) (*UserCoupon, error)
	listMine          func(ctx context.Context, userID int64) ([]MineItem, error)
	consumeQuota      func(ctx context.Context, tx *gorm.DB, couponID int64) (bool, error)
	restoreQuota      func(ctx context.Context, tx *gorm.DB, couponID int64) error
	markUsed          func(ctx context.Context, tx *gorm.DB, userID, couponID int64) (bool, error)
	restoreUserCoupon func(ctx context.Context, tx *gorm.DB, userID, couponID int64) (bool, error)
}

func (f *fakeCouponRepo) Create(ctx context.Context, tx *gorm.DB, c *Coupon) error {
	if f.create != nil {
		return f.create(ctx, tx, c)
	}
	return nil
}

func (f *fakeCouponRepo) GetByCode(ctx context.Context, tx *gorm.DB, code string) (*Coupon, error) {
	if f.getByCode != nil {
		return f.getByCode(ctx, tx, code)
	}
	return nil, ErrNotFound
}

func (f *fakeCouponRepo) CreateUserCoupon(ctx context.Context, tx *gorm.DB, uc *UserCoupon) error {
	if f.createUserCoupon != nil {
		return f.createUserCoupon(ctx, tx, uc)
	}
	return nil
}

func (f *fakeCouponRepo) GetUserCoupon(ctx context.Context, tx *gorm.DB, userID, couponID int64) (*UserCoupon, error) {
	if f.getUserCoupon != nil {
		return f.getUserCoupon(ctx, tx, userID, couponID)
	}
	return nil, ErrNotFound
}

func (f *fakeCouponRepo) ListMine(ctx context.Context, userID int64) ([]MineItem, error) {
	if f.listMine != nil {
		return f.listMine(ctx, userID)
	}
	return nil, nil
}

func (f *fakeCouponRepo) ConsumeQuota(ctx context.Context, tx *gorm.DB, couponID int64) (bool, error) {
	if f.consumeQuota != nil {
		return f.consumeQuota(ctx, tx, couponID)
	}
	return true, nil
}

func (f *fakeCouponRepo) RestoreQuota(ctx context.Context, tx *gorm.DB, couponID int64) error {
	if f.restoreQuota != nil {
		return f.restoreQuota(ctx, tx, couponID)
	}
	return nil
}

func (f *fakeCouponRepo) MarkUsed(ctx context.Context, tx *gorm.DB, userID, couponID int64) (bool, error) {
	if f.markUsed != nil {
		return f.markUsed(ctx, tx, userID, couponID)
	}
	return true, nil
}

func (f *fakeCouponRepo) RestoreUserCoupon(ctx context.Context, tx *gorm.DB, userID, couponID int64) (bool, error) {
	if f.restoreUserCoupon != nil {
		return f.restoreUserCoupon(ctx, tx, userID, couponID)
	}
	return true, nil
}

func testCoupon() *Coupon {
	now := time.Now()
	return &Coupon{
		ID:             5,
		Code:           "SAVE10",
		Name:           "满减券",
		Type:           TypeFixed,
		Value:          1000,
		MinAmountCents: 2000,
		Total:          10,
		Status:         StatusOn,
		StartAt:        now.Add(-time.Hour),
		EndAt:          now.Add(time.Hour),
	}
}

func validCreateReq() CreateCouponReq {
	now := time.Now()
	return CreateCouponReq{
		Code:           " save10 ",
		Name:           " 满减券 ",
		Type:           TypeFixed,
		Value:          1000,
		MinAmountCents: 2000,
		Total:          10,
		StartAt:        now.Add(-time.Hour),
		EndAt:          now.Add(time.Hour),
	}
}

func TestDiscountFor(t *testing.T) {
	tests := []struct {
		name  string
		c     *Coupon
		total int64
		want  int64
	}{
		{name: "nil coupon", c: nil, total: 5000, want: 0},
		{name: "zero total", c: &Coupon{Type: TypeFixed, Value: 100}, total: 0, want: 0},
		{name: "fixed", c: &Coupon{Type: TypeFixed, Value: 1000}, total: 5000, want: 1000},
		{name: "fixed capped at total", c: &Coupon{Type: TypeFixed, Value: 9000}, total: 5000, want: 5000},
		{name: "percent", c: &Coupon{Type: TypePercent, Value: 20}, total: 5000, want: 1000},
		{name: "percent 100", c: &Coupon{Type: TypePercent, Value: 100}, total: 5000, want: 5000},
		{name: "unknown type", c: &Coupon{Type: "other", Value: 100}, total: 5000, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DiscountFor(tt.c, tt.total); got != tt.want {
				t.Fatalf("DiscountFor() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestServiceCreateCoupon(t *testing.T) {
	t.Run("ok normalizes fields", func(t *testing.T) {
		var created *Coupon
		repo := &fakeCouponRepo{create: func(_ context.Context, _ *gorm.DB, c *Coupon) error {
			c.ID = 1
			cp := *c
			created = &cp
			return nil
		}}
		req := validCreateReq()
		got, err := NewService(nil, repo).Create(context.Background(), &req)
		if err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		if created == nil {
			t.Fatal("repo.Create was not called")
		}
		if created.Code != "SAVE10" || created.Name != "满减券" {
			t.Fatalf("created = %+v, want trimmed/uppercased fields", created)
		}
		if created.PerUserLimit != 1 || created.Status != StatusOn {
			t.Fatalf("created = %+v, want limit 1 and status on", created)
		}
		if got.ID != 1 || got.Code != "SAVE10" {
			t.Fatalf("got = %+v", got)
		}
	})

	t.Run("duplicate code", func(t *testing.T) {
		repo := &fakeCouponRepo{create: func(context.Context, *gorm.DB, *Coupon) error {
			return ErrCouponExists
		}}
		req := validCreateReq()
		_, err := NewService(nil, repo).Create(context.Background(), &req)
		if !errors.Is(err, ErrCouponExists) {
			t.Fatalf("err = %v, want %v", err, ErrCouponExists)
		}
	})

	tests := []struct {
		name   string
		mutate func(*CreateCouponReq)
	}{
		{name: "empty code", mutate: func(r *CreateCouponReq) { r.Code = "  " }},
		{name: "empty name", mutate: func(r *CreateCouponReq) { r.Name = "  " }},
		{name: "invalid type", mutate: func(r *CreateCouponReq) { r.Type = "other" }},
		{name: "percent over 100", mutate: func(r *CreateCouponReq) { r.Type = TypePercent; r.Value = 101 }},
		{name: "non-positive value", mutate: func(r *CreateCouponReq) { r.Value = 0 }},
		{name: "non-positive total", mutate: func(r *CreateCouponReq) { r.Total = 0 }},
		{name: "per user limit > 1", mutate: func(r *CreateCouponReq) { r.PerUserLimit = 2 }},
		{name: "negative min amount", mutate: func(r *CreateCouponReq) { r.MinAmountCents = -1 }},
		{name: "end not after start", mutate: func(r *CreateCouponReq) { r.EndAt = r.StartAt }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			repo := &fakeCouponRepo{create: func(context.Context, *gorm.DB, *Coupon) error {
				called = true
				return nil
			}}
			req := validCreateReq()
			tt.mutate(&req)
			_, err := NewService(nil, repo).Create(context.Background(), &req)
			if !errors.Is(err, ErrInvalidParam) {
				t.Fatalf("err = %v, want %v", err, ErrInvalidParam)
			}
			if called {
				t.Fatal("repo.Create should not be called on invalid request")
			}
		})
	}
}

func TestServiceClaim(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		var createdUC *UserCoupon
		consumed := false
		repo := &fakeCouponRepo{
			getByCode: func(context.Context, *gorm.DB, string) (*Coupon, error) {
				return testCoupon(), nil
			},
			getUserCoupon: func(context.Context, *gorm.DB, int64, int64) (*UserCoupon, error) {
				return nil, ErrNotFound
			},
			createUserCoupon: func(_ context.Context, _ *gorm.DB, uc *UserCoupon) error {
				cp := *uc
				createdUC = &cp
				return nil
			},
			consumeQuota: func(context.Context, *gorm.DB, int64) (bool, error) {
				consumed = true
				return true, nil
			},
		}
		got, err := NewService(nil, repo).Claim(context.Background(), 7, " save10 ")
		if err != nil {
			t.Fatalf("Claim() error = %v", err)
		}
		if got.ID != 5 {
			t.Fatalf("got = %+v", got)
		}
		if createdUC == nil || createdUC.UserID != 7 || createdUC.CouponID != 5 || createdUC.Status != UCStatusUnused {
			t.Fatalf("createdUC = %+v", createdUC)
		}
		if !consumed {
			t.Fatal("consumeQuota was not called")
		}
	})

	t.Run("already claimed", func(t *testing.T) {
		createCalled := false
		repo := &fakeCouponRepo{
			getByCode: func(context.Context, *gorm.DB, string) (*Coupon, error) {
				return testCoupon(), nil
			},
			getUserCoupon: func(context.Context, *gorm.DB, int64, int64) (*UserCoupon, error) {
				return &UserCoupon{UserID: 7, CouponID: 5, Status: UCStatusUsed}, nil
			},
			createUserCoupon: func(context.Context, *gorm.DB, *UserCoupon) error {
				createCalled = true
				return nil
			},
		}
		_, err := NewService(nil, repo).Claim(context.Background(), 7, "SAVE10")
		if !errors.Is(err, ErrAlreadyClaimed) {
			t.Fatalf("err = %v, want %v", err, ErrAlreadyClaimed)
		}
		if createCalled {
			t.Fatal("CreateUserCoupon should not be called")
		}
	})

	t.Run("sold out", func(t *testing.T) {
		repo := &fakeCouponRepo{
			getByCode: func(context.Context, *gorm.DB, string) (*Coupon, error) {
				return testCoupon(), nil
			},
			consumeQuota: func(context.Context, *gorm.DB, int64) (bool, error) {
				return false, nil
			},
		}
		_, err := NewService(nil, repo).Claim(context.Background(), 7, "SAVE10")
		if !errors.Is(err, ErrUnavailable) {
			t.Fatalf("err = %v, want %v", err, ErrUnavailable)
		}
	})

	tests := []struct {
		name   string
		mutate func(*Coupon)
	}{
		{name: "disabled", mutate: func(c *Coupon) { c.Status = StatusOff }},
		{name: "not started", mutate: func(c *Coupon) { c.StartAt = time.Now().Add(time.Hour); c.EndAt = time.Now().Add(2 * time.Hour) }},
		{name: "expired", mutate: func(c *Coupon) { c.StartAt = time.Now().Add(-2 * time.Hour); c.EndAt = time.Now().Add(-time.Hour) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cp := testCoupon()
			tt.mutate(cp)
			repo := &fakeCouponRepo{
				getByCode: func(context.Context, *gorm.DB, string) (*Coupon, error) { return cp, nil },
			}
			_, err := NewService(nil, repo).Claim(context.Background(), 7, "SAVE10")
			if !errors.Is(err, ErrUnavailable) {
				t.Fatalf("err = %v, want %v", err, ErrUnavailable)
			}
		})
	}

	t.Run("not found", func(t *testing.T) {
		repo := &fakeCouponRepo{}
		_, err := NewService(nil, repo).Claim(context.Background(), 7, "NONE")
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v, want %v", err, ErrNotFound)
		}
	})

	t.Run("duplicate insert race", func(t *testing.T) {
		repo := &fakeCouponRepo{
			getByCode: func(context.Context, *gorm.DB, string) (*Coupon, error) {
				return testCoupon(), nil
			},
			createUserCoupon: func(context.Context, *gorm.DB, *UserCoupon) error {
				return ErrAlreadyClaimed
			},
		}
		_, err := NewService(nil, repo).Claim(context.Background(), 7, "SAVE10")
		if !errors.Is(err, ErrAlreadyClaimed) {
			t.Fatalf("err = %v, want %v", err, ErrAlreadyClaimed)
		}
	})

	t.Run("empty code", func(t *testing.T) {
		_, err := NewService(nil, &fakeCouponRepo{}).Claim(context.Background(), 7, "  ")
		if !errors.Is(err, ErrInvalidParam) {
			t.Fatalf("err = %v, want %v", err, ErrInvalidParam)
		}
	})
}

func TestServiceLockForOrder(t *testing.T) {
	t.Run("fixed coupon", func(t *testing.T) {
		marked := false
		repo := &fakeCouponRepo{
			getByCode: func(context.Context, *gorm.DB, string) (*Coupon, error) {
				return testCoupon(), nil
			},
			getUserCoupon: func(context.Context, *gorm.DB, int64, int64) (*UserCoupon, error) {
				return &UserCoupon{UserID: 7, CouponID: 5, Status: UCStatusUnused}, nil
			},
			markUsed: func(_ context.Context, _ *gorm.DB, userID, couponID int64) (bool, error) {
				marked = true
				if userID != 7 || couponID != 5 {
					t.Errorf("markUsed got user=%d coupon=%d", userID, couponID)
				}
				return true, nil
			},
		}
		id, discount, err := NewService(nil, repo).LockForOrder(context.Background(), nil, 7, "SAVE10", 5000)
		if err != nil {
			t.Fatalf("LockForOrder() error = %v", err)
		}
		if id != 5 || discount != 1000 {
			t.Fatalf("(id, discount) = (%d, %d), want (5, 1000)", id, discount)
		}
		if !marked {
			t.Fatal("MarkUsed was not called")
		}
	})

	t.Run("percent coupon", func(t *testing.T) {
		cp := testCoupon()
		cp.Type = TypePercent
		cp.Value = 15
		cp.MinAmountCents = 0
		repo := &fakeCouponRepo{
			getByCode: func(context.Context, *gorm.DB, string) (*Coupon, error) { return cp, nil },
			getUserCoupon: func(context.Context, *gorm.DB, int64, int64) (*UserCoupon, error) {
				return &UserCoupon{Status: UCStatusUnused}, nil
			},
		}
		_, discount, err := NewService(nil, repo).LockForOrder(context.Background(), nil, 7, "SAVE15", 10000)
		if err != nil {
			t.Fatalf("LockForOrder() error = %v", err)
		}
		if discount != 1500 {
			t.Fatalf("discount = %d, want 1500", discount)
		}
	})

	tests := []struct {
		name      string
		getCoupon func(context.Context, *gorm.DB, string) (*Coupon, error)
		getUC     func(context.Context, *gorm.DB, int64, int64) (*UserCoupon, error)
		markOK    bool
		total     int64
		wantErr   error
	}{
		{
			name:      "coupon not found",
			getCoupon: func(context.Context, *gorm.DB, string) (*Coupon, error) { return nil, ErrNotFound },
			wantErr:   ErrUnavailable,
		},
		{
			name:      "not claimed",
			getCoupon: func(context.Context, *gorm.DB, string) (*Coupon, error) { return testCoupon(), nil },
			getUC:     func(context.Context, *gorm.DB, int64, int64) (*UserCoupon, error) { return nil, ErrNotFound },
			wantErr:   ErrUnavailable,
		},
		{
			name:      "already used",
			getCoupon: func(context.Context, *gorm.DB, string) (*Coupon, error) { return testCoupon(), nil },
			getUC: func(context.Context, *gorm.DB, int64, int64) (*UserCoupon, error) {
				return &UserCoupon{Status: UCStatusUsed}, nil
			},
			wantErr: ErrUnavailable,
		},
		{
			name:      "below min amount",
			getCoupon: func(context.Context, *gorm.DB, string) (*Coupon, error) { return testCoupon(), nil },
			getUC: func(context.Context, *gorm.DB, int64, int64) (*UserCoupon, error) {
				return &UserCoupon{Status: UCStatusUnused}, nil
			},
			total:   1000,
			wantErr: ErrUnavailable,
		},
		{
			name:      "mark used race",
			getCoupon: func(context.Context, *gorm.DB, string) (*Coupon, error) { return testCoupon(), nil },
			getUC: func(context.Context, *gorm.DB, int64, int64) (*UserCoupon, error) {
				return &UserCoupon{Status: UCStatusUnused}, nil
			},
			markOK:  false,
			total:   5000,
			wantErr: ErrUnavailable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			markCalled := false
			repo := &fakeCouponRepo{
				getByCode:     tt.getCoupon,
				getUserCoupon: tt.getUC,
				markUsed: func(context.Context, *gorm.DB, int64, int64) (bool, error) {
					markCalled = true
					return tt.markOK, nil
				},
			}
			total := tt.total
			if total == 0 {
				total = 5000
			}
			_, _, err := NewService(nil, repo).LockForOrder(context.Background(), nil, 7, "SAVE10", total)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.name == "below min amount" || tt.name == "already used" || tt.name == "not claimed" {
				if markCalled {
					t.Fatal("MarkUsed should not be called")
				}
			}
		})
	}
}

func TestServiceReleaseForOrder(t *testing.T) {
	t.Run("restored then quota returned", func(t *testing.T) {
		quotaRestored := false
		repo := &fakeCouponRepo{
			restoreUserCoupon: func(context.Context, *gorm.DB, int64, int64) (bool, error) {
				return true, nil
			},
			restoreQuota: func(_ context.Context, _ *gorm.DB, couponID int64) error {
				quotaRestored = true
				if couponID != 5 {
					t.Errorf("couponID = %d, want 5", couponID)
				}
				return nil
			},
		}
		if err := NewService(nil, repo).ReleaseForOrder(context.Background(), nil, 7, 5); err != nil {
			t.Fatalf("ReleaseForOrder() error = %v", err)
		}
		if !quotaRestored {
			t.Fatal("RestoreQuota was not called")
		}
	})

	t.Run("already unused is idempotent", func(t *testing.T) {
		quotaRestored := false
		repo := &fakeCouponRepo{
			restoreUserCoupon: func(context.Context, *gorm.DB, int64, int64) (bool, error) {
				return false, nil
			},
			restoreQuota: func(context.Context, *gorm.DB, int64) error {
				quotaRestored = true
				return nil
			},
		}
		if err := NewService(nil, repo).ReleaseForOrder(context.Background(), nil, 7, 5); err != nil {
			t.Fatalf("ReleaseForOrder() error = %v", err)
		}
		if quotaRestored {
			t.Fatal("RestoreQuota should not be called when coupon was not used")
		}
	})

	t.Run("error propagates", func(t *testing.T) {
		repo := &fakeCouponRepo{
			restoreUserCoupon: func(context.Context, *gorm.DB, int64, int64) (bool, error) {
				return false, errFake
			},
		}
		err := NewService(nil, repo).ReleaseForOrder(context.Background(), nil, 7, 5)
		if !errors.Is(err, errFake) {
			t.Fatalf("err = %v, want %v", err, errFake)
		}
	})
}

func TestServiceMine(t *testing.T) {
	rows := []MineItem{{UserCouponID: 1, CouponID: 5, Code: "SAVE10"}}
	repo := &fakeCouponRepo{listMine: func(context.Context, int64) ([]MineItem, error) { return rows, nil }}
	got, err := NewService(nil, repo).Mine(context.Background(), 7)
	if err != nil {
		t.Fatalf("Mine() error = %v", err)
	}
	if len(got) != 1 || got[0].Code != "SAVE10" {
		t.Fatalf("got = %+v", got)
	}
}
