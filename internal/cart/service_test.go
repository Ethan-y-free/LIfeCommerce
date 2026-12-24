package cart

import (
	"context"
	"errors"
	"testing"

	"github.com/Ethan-y-free/shop-go/internal/product"
)

var errFake = errors.New("fake error")

type fakeStore struct {
	data     map[int64]map[int64]int
	getErr   error
	setErr   error
	delErr   error
	clearErr error
}

func newFakeStore() *fakeStore {
	return &fakeStore{data: make(map[int64]map[int64]int)}
}

func (f *fakeStore) seed(userID int64, items map[int64]int) {
	cp := make(map[int64]int, len(items))
	for k, v := range items {
		cp[k] = v
	}
	f.data[userID] = cp
}

func (f *fakeStore) Get(_ context.Context, userID int64) (map[int64]int, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	out := make(map[int64]int)
	for k, v := range f.data[userID] {
		out[k] = v
	}
	return out, nil
}

func (f *fakeStore) Set(_ context.Context, userID, productID int64, quantity int) error {
	if f.setErr != nil {
		return f.setErr
	}
	if f.data[userID] == nil {
		f.data[userID] = make(map[int64]int)
	}
	f.data[userID][productID] = quantity
	return nil
}

func (f *fakeStore) Delete(_ context.Context, userID, productID int64) error {
	if f.delErr != nil {
		return f.delErr
	}
	delete(f.data[userID], productID)
	return nil
}

func (f *fakeStore) Clear(_ context.Context, userID int64) error {
	if f.clearErr != nil {
		return f.clearErr
	}
	delete(f.data, userID)
	return nil
}

type fakeProducts struct {
	rows map[int64]product.Product
	err  error
}

func (f *fakeProducts) GetByIDs(_ context.Context, ids []int64) ([]product.Product, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := make([]product.Product, 0, len(ids))
	for _, id := range ids {
		if p, ok := f.rows[id]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func testProduct(id int64, price int64, stock int, status int8) product.Product {
	return product.Product{
		ID:         id,
		Name:       "p",
		PriceCents: price,
		Stock:      stock,
		Status:     status,
		ImageURL:   "img",
	}
}

func newCartService(store Store, products ProductReader) *Service {
	return NewService(store, products)
}

func TestServiceGet_BuildsCart(t *testing.T) {
	store := newFakeStore()
	store.seed(7, map[int64]int{1: 2, 2: 3, 3: 1, 4: 5})
	products := &fakeProducts{rows: map[int64]product.Product{
		1: testProduct(1, 100, 5, product.StatusOnSale),
		2: testProduct(2, 250, 1, product.StatusOnSale),
		3: testProduct(3, 50, 10, product.StatusOffSale),
		// 4 物理删除，构建时静默跳过
	}}

	resp, err := newCartService(store, products).Get(context.Background(), 7)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if len(resp.Items) != 3 {
		t.Fatalf("items len = %d, want 3", len(resp.Items))
	}
	if resp.Items[0].ProductID != 1 || resp.Items[1].ProductID != 2 || resp.Items[2].ProductID != 3 {
		t.Fatalf("items not sorted by product id: %+v", resp.Items)
	}
	if !resp.Items[0].Available || resp.Items[0].AmountCents != 200 {
		t.Fatalf("item0 = %+v", resp.Items[0])
	}
	if resp.Items[1].Available {
		t.Fatalf("item1 should be unavailable (stock 1 < qty 3): %+v", resp.Items[1])
	}
	if resp.Items[2].Available {
		t.Fatalf("item2 should be unavailable (off sale): %+v", resp.Items[2])
	}
	if resp.TotalQuantity != 6 {
		t.Errorf("TotalQuantity = %d, want 6", resp.TotalQuantity)
	}
	if resp.TotalAmountCents != 200+750+50 {
		t.Errorf("TotalAmountCents = %d, want %d", resp.TotalAmountCents, 200+750+50)
	}
}

func TestServiceGet_EmptyAndErrors(t *testing.T) {
	t.Run("empty cart is not nil", func(t *testing.T) {
		resp, err := newCartService(newFakeStore(), &fakeProducts{}).Get(context.Background(), 1)
		if err != nil {
			t.Fatalf("Get() error = %v", err)
		}
		if resp.Items == nil || len(resp.Items) != 0 {
			t.Fatalf("Items = %#v, want empty slice", resp.Items)
		}
	})
	t.Run("store error", func(t *testing.T) {
		store := newFakeStore()
		store.getErr = errFake
		_, err := newCartService(store, &fakeProducts{}).Get(context.Background(), 1)
		if !errors.Is(err, errFake) {
			t.Fatalf("err = %v, want %v", err, errFake)
		}
	})
	t.Run("product reader error", func(t *testing.T) {
		store := newFakeStore()
		store.seed(1, map[int64]int{1: 1})
		products := &fakeProducts{err: errFake}
		_, err := newCartService(store, products).Get(context.Background(), 1)
		if !errors.Is(err, errFake) {
			t.Fatalf("err = %v, want %v", err, errFake)
		}
	})
}

func TestServiceAdd(t *testing.T) {
	newProducts := func() *fakeProducts {
		return &fakeProducts{rows: map[int64]product.Product{
			1: testProduct(1, 100, 5, product.StatusOnSale),
			2: testProduct(2, 100, 5, product.StatusOffSale),
			3: testProduct(3, 100, 2, product.StatusOnSale),
			4: testProduct(4, 100, 500, product.StatusOnSale),
		}}
	}

	t.Run("add new item", func(t *testing.T) {
		store := newFakeStore()
		resp, err := newCartService(store, newProducts()).Add(context.Background(), 7, 1, 2)
		if err != nil {
			t.Fatalf("Add() error = %v", err)
		}
		if store.data[7][1] != 2 {
			t.Fatalf("stored qty = %d, want 2", store.data[7][1])
		}
		if resp.TotalQuantity != 2 || resp.TotalAmountCents != 200 {
			t.Fatalf("resp = %+v", resp)
		}
	})

	t.Run("merge existing quantity up to stock", func(t *testing.T) {
		store := newFakeStore()
		store.seed(7, map[int64]int{1: 3})
		resp, err := newCartService(store, newProducts()).Add(context.Background(), 7, 1, 2)
		if err != nil {
			t.Fatalf("Add() error = %v", err)
		}
		if store.data[7][1] != 5 {
			t.Fatalf("stored qty = %d, want 5", store.data[7][1])
		}
		if resp.TotalQuantity != 5 {
			t.Fatalf("resp = %+v", resp)
		}
	})

	tests := []struct {
		name      string
		seed      map[int64]int
		productID int64
		quantity  int
		wantErr   error
	}{
		{name: "zero quantity", productID: 1, quantity: 0, wantErr: ErrInvalidParam},
		{name: "over max", productID: 1, quantity: 100, wantErr: ErrInvalidParam},
		{name: "product missing", productID: 99, quantity: 1, wantErr: ErrNotFound},
		{name: "product off sale", productID: 2, quantity: 1, wantErr: ErrInvalidParam},
		{name: "over stock", productID: 3, quantity: 3, wantErr: ErrInsufficientStock},
		{name: "merged over stock", seed: map[int64]int{3: 2}, productID: 3, quantity: 1, wantErr: ErrInsufficientStock},
		{name: "merged over max quantity", seed: map[int64]int{4: 98}, productID: 4, quantity: 2, wantErr: ErrInvalidParam},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newFakeStore()
			if tt.seed != nil {
				store.seed(7, tt.seed)
			}
			_, err := newCartService(store, newProducts()).Add(context.Background(), 7, tt.productID, tt.quantity)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}

	t.Run("store set error", func(t *testing.T) {
		store := newFakeStore()
		store.setErr = errFake
		_, err := newCartService(store, newProducts()).Add(context.Background(), 7, 1, 1)
		if !errors.Is(err, errFake) {
			t.Fatalf("err = %v, want %v", err, errFake)
		}
	})
}

func TestServiceUpdate(t *testing.T) {
	products := &fakeProducts{rows: map[int64]product.Product{
		1: testProduct(1, 100, 5, product.StatusOnSale),
		2: testProduct(2, 100, 5, product.StatusOffSale),
	}}

	t.Run("overwrite", func(t *testing.T) {
		store := newFakeStore()
		store.seed(7, map[int64]int{1: 2})
		resp, err := newCartService(store, products).Update(context.Background(), 7, 1, 4)
		if err != nil {
			t.Fatalf("Update() error = %v", err)
		}
		if store.data[7][1] != 4 || resp.TotalQuantity != 4 {
			t.Fatalf("stored=%d resp=%+v", store.data[7][1], resp)
		}
	})

	t.Run("zero removes", func(t *testing.T) {
		store := newFakeStore()
		store.seed(7, map[int64]int{1: 2})
		resp, err := newCartService(store, products).Update(context.Background(), 7, 1, 0)
		if err != nil {
			t.Fatalf("Update() error = %v", err)
		}
		if _, ok := store.data[7][1]; ok || len(resp.Items) != 0 {
			t.Fatalf("item should be removed, store=%v resp=%+v", store.data[7], resp)
		}
	})

	tests := []struct {
		name      string
		productID int64
		quantity  int
		wantErr   error
	}{
		{name: "negative quantity", productID: 1, quantity: -1, wantErr: ErrInvalidParam},
		{name: "over max", productID: 1, quantity: 100, wantErr: ErrInvalidParam},
		{name: "product missing", productID: 99, quantity: 1, wantErr: ErrNotFound},
		{name: "off sale", productID: 2, quantity: 1, wantErr: ErrInvalidParam},
		{name: "over stock", productID: 1, quantity: 6, wantErr: ErrInsufficientStock},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newFakeStore()
			store.seed(7, map[int64]int{1: 1})
			_, err := newCartService(store, products).Update(context.Background(), 7, tt.productID, tt.quantity)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestServiceRemoveAndClear(t *testing.T) {
	store := newFakeStore()
	store.seed(7, map[int64]int{1: 2, 2: 1})
	products := &fakeProducts{rows: map[int64]product.Product{
		1: testProduct(1, 100, 5, product.StatusOnSale),
		2: testProduct(2, 100, 5, product.StatusOnSale),
	}}
	svc := newCartService(store, products)

	resp, err := svc.Remove(context.Background(), 7, 1)
	if err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if len(resp.Items) != 1 || resp.Items[0].ProductID != 2 {
		t.Fatalf("resp = %+v", resp)
	}

	if err := svc.Clear(context.Background(), 7); err != nil {
		t.Fatalf("Clear() error = %v", err)
	}
	if _, ok := store.data[7]; ok {
		t.Fatal("clear should delete user's cart")
	}
}
