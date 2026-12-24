package product

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

var errFake = errors.New("fake repo error")

// fakeRepo 用函数字段控制每个方法的返回值，没设置的方法返回安全默认值。
type fakeRepo struct {
	listCategories func(ctx context.Context) ([]Category, error)
	getCategory    func(ctx context.Context, id int64) (*Category, error)
	createCategory func(ctx context.Context, c *Category) error
	updateCategory func(ctx context.Context, c *Category) error
	deleteCategory func(ctx context.Context, id int64) error

	listProducts  func(ctx context.Context, q *ListProductsReq) ([]Product, int64, error)
	getProduct    func(ctx context.Context, id int64) (*Product, error)
	getByIDs      func(ctx context.Context, ids []int64) ([]Product, error)
	createProduct func(ctx context.Context, p *Product) error
	updateProduct func(ctx context.Context, id int64, fields map[string]any) error
	deleteProduct func(ctx context.Context, id int64) error
}

var _ Repository = (*fakeRepo)(nil)

func (f *fakeRepo) ListCategories(ctx context.Context) ([]Category, error) {
	if f.listCategories != nil {
		return f.listCategories(ctx)
	}
	return nil, nil
}

func (f *fakeRepo) GetCategory(ctx context.Context, id int64) (*Category, error) {
	if f.getCategory != nil {
		return f.getCategory(ctx, id)
	}
	return nil, ErrNotFound
}

func (f *fakeRepo) CreateCategory(ctx context.Context, c *Category) error {
	if f.createCategory != nil {
		return f.createCategory(ctx, c)
	}
	return nil
}

func (f *fakeRepo) UpdateCategory(ctx context.Context, c *Category) error {
	if f.updateCategory != nil {
		return f.updateCategory(ctx, c)
	}
	return nil
}

func (f *fakeRepo) DeleteCategory(ctx context.Context, id int64) error {
	if f.deleteCategory != nil {
		return f.deleteCategory(ctx, id)
	}
	return nil
}

func (f *fakeRepo) ListProducts(ctx context.Context, q *ListProductsReq) ([]Product, int64, error) {
	if f.listProducts != nil {
		return f.listProducts(ctx, q)
	}
	return nil, 0, nil
}

func (f *fakeRepo) GetProduct(ctx context.Context, id int64) (*Product, error) {
	if f.getProduct != nil {
		return f.getProduct(ctx, id)
	}
	return nil, ErrNotFound
}

func (f *fakeRepo) GetByIDs(ctx context.Context, ids []int64) ([]Product, error) {
	if f.getByIDs != nil {
		return f.getByIDs(ctx, ids)
	}
	return nil, nil
}

func (f *fakeRepo) CreateProduct(ctx context.Context, p *Product) error {
	if f.createProduct != nil {
		return f.createProduct(ctx, p)
	}
	return nil
}

func (f *fakeRepo) UpdateProduct(ctx context.Context, id int64, fields map[string]any) error {
	if f.updateProduct != nil {
		return f.updateProduct(ctx, id, fields)
	}
	return nil
}

func (f *fakeRepo) DeleteProduct(ctx context.Context, id int64) error {
	if f.deleteProduct != nil {
		return f.deleteProduct(ctx, id)
	}
	return nil
}

// ---------- 测试辅助 ----------

func ptrStr(s string) *string { return &s }
func ptrI64(v int64) *int64   { return &v }
func ptrInt(v int) *int       { return &v }
func ptrI8(v int8) *int8      { return &v }

func assertErrIs(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("error = %v, want %v", got, want)
	}
}

func newTestProduct(now time.Time) *Product {
	return &Product{
		ID:          7,
		CategoryID:  3,
		Name:        "phone",
		Description: "a phone",
		PriceCents:  1999,
		Stock:       10,
		Status:      StatusOnSale,
		ImageURL:    "http://example.com/phone.png",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// ---------- 商品 ----------

func TestServiceGetProduct(t *testing.T) {
	now := time.Date(2026, 12, 10, 8, 30, 0, 0, time.UTC)

	tests := []struct {
		name    string
		repoErr error
		status  int8
		wantErr error
	}{
		{name: "on sale", status: StatusOnSale},
		{name: "off sale", status: StatusOffSale, wantErr: ErrNotFound},
		{name: "not found", repoErr: ErrNotFound, wantErr: ErrNotFound},
		{name: "repo error", repoErr: errFake, wantErr: errFake},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestProduct(now)
			p.Status = tt.status
			repo := &fakeRepo{
				getProduct: func(context.Context, int64) (*Product, error) {
					if tt.repoErr != nil {
						return nil, tt.repoErr
					}
					return p, nil
				},
			}

			got, err := NewService(repo, nil).GetProduct(context.Background(), p.ID)
			if tt.wantErr != nil {
				assertErrIs(t, err, tt.wantErr)
				if got != nil {
					t.Fatalf("got = %+v, want nil", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("GetProduct() error = %v", err)
			}
			if got.ID != p.ID || got.Name != p.Name || got.PriceCents != p.PriceCents {
				t.Fatalf("got = %+v, want product fields from %+v", got, p)
			}
			if got.CreatedAt != "2026-12-10T08:30:00Z" {
				t.Errorf("CreatedAt = %q, want %q", got.CreatedAt, "2026-12-10T08:30:00Z")
			}
		})
	}
}

func TestServiceListProducts(t *testing.T) {
	tests := []struct {
		name         string
		in           ListProductsReq
		wantPage     int
		wantPageSize int
		wantSort     string
	}{
		{name: "defaults", in: ListProductsReq{}, wantPage: 1, wantPageSize: 20, wantSort: "new"},
		{name: "keeps page", in: ListProductsReq{Page: 3, PageSize: 10}, wantPage: 3, wantPageSize: 10, wantSort: "new"},
		{name: "caps page size", in: ListProductsReq{PageSize: 1000}, wantPage: 1, wantPageSize: 100, wantSort: "new"},
		{name: "invalid sort falls back", in: ListProductsReq{Sort: "id; DROP TABLE"}, wantPage: 1, wantPageSize: 20, wantSort: "new"},
		{name: "valid sort kept", in: ListProductsReq{Sort: "price_asc"}, wantPage: 1, wantPageSize: 20, wantSort: "price_asc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := tt.in
			var gotReq *ListProductsReq
			repo := &fakeRepo{
				listProducts: func(_ context.Context, q *ListProductsReq) ([]Product, int64, error) {
					gotReq = q
					return []Product{{ID: 1, Name: "a"}}, 1, nil
				},
			}

			resp, err := NewService(repo, nil).ListProducts(context.Background(), &req)
			if err != nil {
				t.Fatalf("ListProducts() error = %v", err)
			}
			if gotReq.Page != tt.wantPage || gotReq.PageSize != tt.wantPageSize || gotReq.Sort != tt.wantSort {
				t.Errorf("repo got page=%d size=%d sort=%q, want page=%d size=%d sort=%q",
					gotReq.Page, gotReq.PageSize, gotReq.Sort, tt.wantPage, tt.wantPageSize, tt.wantSort)
			}
			if resp.Page != tt.wantPage || resp.PageSize != tt.wantPageSize || resp.Total != 1 {
				t.Errorf("resp page=%d size=%d total=%d, want page=%d size=%d total=1",
					resp.Page, resp.PageSize, resp.Total, tt.wantPage, tt.wantPageSize)
			}
			if len(resp.Items) != 1 || resp.Items[0].ID != 1 {
				t.Fatalf("items = %+v, want one item with ID 1", resp.Items)
			}
		})
	}
}

func TestServiceListProducts_EmptyAndError(t *testing.T) {
	t.Run("empty list is not nil", func(t *testing.T) {
		repo := &fakeRepo{
			listProducts: func(context.Context, *ListProductsReq) ([]Product, int64, error) {
				return nil, 0, nil
			},
		}
		resp, err := NewService(repo, nil).ListProducts(context.Background(), &ListProductsReq{})
		if err != nil {
			t.Fatalf("ListProducts() error = %v", err)
		}
		if resp.Items == nil {
			t.Fatal("Items = nil, want empty slice")
		}
		if len(resp.Items) != 0 || resp.Total != 0 {
			t.Fatalf("resp = %+v, want empty", resp)
		}
	})

	t.Run("repo error", func(t *testing.T) {
		repo := &fakeRepo{
			listProducts: func(context.Context, *ListProductsReq) ([]Product, int64, error) {
				return nil, 0, errFake
			},
		}
		_, err := NewService(repo, nil).ListProducts(context.Background(), &ListProductsReq{})
		assertErrIs(t, err, errFake)
	})
}

func TestServiceCreateProduct(t *testing.T) {
	validReq := func() CreateProductReq {
		return CreateProductReq{
			CategoryID:  2,
			Name:        "  phone  ",
			Description: "a phone",
			PriceCents:  1999,
			Stock:       10,
			ImageURL:    "http://example.com/phone.png",
		}
	}

	tests := []struct {
		name      string
		req       CreateProductReq
		cat       *Category
		catErr    error
		createErr error
		wantErr   error
	}{
		{name: "ok", req: validReq(), cat: &Category{ID: 2}},
		{name: "empty name", req: func() CreateProductReq { r := validReq(); r.Name = "   "; return r }(), cat: &Category{ID: 2}, wantErr: ErrInvalidParam},
		{name: "name too long", req: func() CreateProductReq { r := validReq(); r.Name = strings.Repeat("名", 129); return r }(), cat: &Category{ID: 2}, wantErr: ErrInvalidParam},
		{name: "invalid category id", req: func() CreateProductReq { r := validReq(); r.CategoryID = 0; return r }(), cat: &Category{ID: 2}, wantErr: ErrInvalidParam},
		{name: "zero price", req: func() CreateProductReq { r := validReq(); r.PriceCents = 0; return r }(), cat: &Category{ID: 2}, wantErr: ErrInvalidParam},
		{name: "negative stock", req: func() CreateProductReq { r := validReq(); r.Stock = -1; return r }(), cat: &Category{ID: 2}, wantErr: ErrInvalidParam},
		{name: "category not found", req: validReq(), catErr: ErrNotFound, wantErr: ErrInvalidParam},
		{name: "category repo error", req: validReq(), catErr: errFake, wantErr: errFake},
		{name: "create repo error", req: validReq(), cat: &Category{ID: 2}, createErr: errFake, wantErr: errFake},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var created *Product
			repo := &fakeRepo{
				getCategory: func(context.Context, int64) (*Category, error) {
					if tt.catErr != nil {
						return nil, tt.catErr
					}
					if tt.cat == nil {
						return nil, ErrNotFound
					}
					return tt.cat, nil
				},
				createProduct: func(_ context.Context, p *Product) error {
					cp := *p
					created = &cp
					return tt.createErr
				},
			}

			got, err := NewService(repo, nil).CreateProduct(context.Background(), &tt.req)
			if tt.wantErr != nil {
				assertErrIs(t, err, tt.wantErr)
				if got != nil {
					t.Fatalf("got = %+v, want nil", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("CreateProduct() error = %v", err)
			}
			if created == nil {
				t.Fatal("repo.CreateProduct was not called")
			}
			if created.Name != "phone" || created.CategoryID != 2 || created.PriceCents != 1999 || created.Stock != 10 {
				t.Fatalf("created = %+v, want normalized product", created)
			}
			if created.Status != StatusOnSale {
				t.Errorf("Status = %d, want %d", created.Status, StatusOnSale)
			}
			if got.Name != "phone" || got.CategoryID != 2 {
				t.Errorf("resp = %+v, want mapped product", got)
			}
		})
	}
}

func TestServiceUpdateProduct_Invalid(t *testing.T) {
	tests := []struct {
		name    string
		req     UpdateProductReq
		wantErr error
	}{
		{name: "invalid category id", req: UpdateProductReq{CategoryID: ptrI64(0)}, wantErr: ErrInvalidParam},
		{name: "blank name", req: UpdateProductReq{Name: ptrStr("   ")}, wantErr: ErrInvalidParam},
		{name: "name too long", req: UpdateProductReq{Name: ptrStr(strings.Repeat("名", 129))}, wantErr: ErrInvalidParam},
		{name: "zero price", req: UpdateProductReq{PriceCents: ptrI64(0)}, wantErr: ErrInvalidParam},
		{name: "negative stock", req: UpdateProductReq{Stock: ptrInt(-1)}, wantErr: ErrInvalidParam},
		{name: "invalid status", req: UpdateProductReq{Status: ptrI8(2)}, wantErr: ErrInvalidParam},
		{name: "category not found", req: UpdateProductReq{CategoryID: ptrI64(99)}, wantErr: ErrInvalidParam},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updated := false
			repo := &fakeRepo{
				getProduct: func(context.Context, int64) (*Product, error) {
					return newTestProduct(time.Now()), nil
				},
				getCategory: func(context.Context, int64) (*Category, error) {
					return nil, ErrNotFound
				},
				updateProduct: func(context.Context, int64, map[string]any) error {
					updated = true
					return nil
				},
			}

			_, err := NewService(repo, nil).UpdateProduct(context.Background(), 7, &tt.req)
			assertErrIs(t, err, tt.wantErr)
			if updated {
				t.Fatal("repo.UpdateProduct should not be called")
			}
		})
	}
}

func TestServiceUpdateProduct_NotFound(t *testing.T) {
	repo := &fakeRepo{
		getProduct: func(context.Context, int64) (*Product, error) {
			return nil, ErrNotFound
		},
	}
	_, err := NewService(repo, nil).UpdateProduct(context.Background(), 99, &UpdateProductReq{Name: ptrStr("new")})
	assertErrIs(t, err, ErrNotFound)
}

func TestServiceUpdateProduct_NoFields(t *testing.T) {
	updated := false
	repo := &fakeRepo{
		getProduct: func(context.Context, int64) (*Product, error) {
			return newTestProduct(time.Now()), nil
		},
		updateProduct: func(context.Context, int64, map[string]any) error {
			updated = true
			return nil
		},
	}

	got, err := NewService(repo, nil).UpdateProduct(context.Background(), 7, &UpdateProductReq{})
	if err != nil {
		t.Fatalf("UpdateProduct() error = %v", err)
	}
	if updated {
		t.Fatal("repo.UpdateProduct should not be called when no fields are set")
	}
	if got.ID != 7 {
		t.Fatalf("got ID = %d, want 7", got.ID)
	}
}

func TestServiceUpdateProduct_OK(t *testing.T) {
	p := newTestProduct(time.Now())
	var captured map[string]any

	repo := &fakeRepo{
		getProduct: func(context.Context, int64) (*Product, error) {
			cp := *p
			return &cp, nil
		},
		getCategory: func(_ context.Context, id int64) (*Category, error) {
			return &Category{ID: id, Status: StatusOnSale}, nil
		},
		updateProduct: func(_ context.Context, id int64, fields map[string]any) error {
			captured = fields
			if v, ok := fields["category_id"]; ok {
				p.CategoryID = v.(int64)
			}
			if v, ok := fields["name"]; ok {
				p.Name = v.(string)
			}
			if v, ok := fields["price_cents"]; ok {
				p.PriceCents = v.(int64)
			}
			if v, ok := fields["stock"]; ok {
				p.Stock = v.(int)
			}
			if v, ok := fields["status"]; ok {
				p.Status = v.(int8)
			}
			return nil
		},
	}

	req := &UpdateProductReq{
		CategoryID: ptrI64(2),
		Name:       ptrStr("  new phone  "),
		PriceCents: ptrI64(2999),
		Stock:      ptrInt(8),
		Status:     ptrI8(StatusOffSale),
	}

	got, err := NewService(repo, nil).UpdateProduct(context.Background(), p.ID, req)
	if err != nil {
		t.Fatalf("UpdateProduct() error = %v", err)
	}

	wantFields := map[string]any{
		"category_id": int64(2),
		"name":        "new phone",
		"price_cents": int64(2999),
		"stock":       8,
		"status":      StatusOffSale,
	}
	if !reflect.DeepEqual(captured, wantFields) {
		t.Fatalf("fields = %#v, want %#v", captured, wantFields)
	}
	if got.Name != "new phone" || got.CategoryID != 2 || got.PriceCents != 2999 || got.Stock != 8 || got.Status != StatusOffSale {
		t.Fatalf("resp = %+v, want updated values", got)
	}
}

func TestServiceDeleteProduct(t *testing.T) {
	tests := []struct {
		name    string
		repoErr error
		wantErr error
	}{
		{name: "ok"},
		{name: "not found", repoErr: ErrNotFound, wantErr: ErrNotFound},
		{name: "repo error", repoErr: errFake, wantErr: errFake},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepo{
				deleteProduct: func(context.Context, int64) error {
					return tt.repoErr
				},
			}
			err := NewService(repo, nil).DeleteProduct(context.Background(), 1)
			if tt.wantErr == nil {
				if err != nil {
					t.Fatalf("DeleteProduct() error = %v", err)
				}
				return
			}
			assertErrIs(t, err, tt.wantErr)
		})
	}
}

// ---------- 分类 ----------

func TestServiceListCategories(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	repo := &fakeRepo{
		listCategories: func(context.Context) ([]Category, error) {
			return []Category{
				{ID: 1, Name: "数码", Sort: 1, Status: StatusOnSale, CreatedAt: now, UpdatedAt: now},
				{ID: 2, Name: "图书", Sort: 2, Status: StatusOnSale, CreatedAt: now, UpdatedAt: now},
			}, nil
		},
	}

	got, err := NewService(repo, nil).ListCategories(context.Background())
	if err != nil {
		t.Fatalf("ListCategories() error = %v", err)
	}
	if len(got) != 2 || got[0].Name != "数码" || got[1].ID != 2 {
		t.Fatalf("got = %+v", got)
	}
	if got[0].CreatedAt != "2026-12-10T09:00:00Z" {
		t.Errorf("CreatedAt = %q", got[0].CreatedAt)
	}
}

func TestServiceListCategories_Error(t *testing.T) {
	repo := &fakeRepo{
		listCategories: func(context.Context) ([]Category, error) {
			return nil, errFake
		},
	}
	_, err := NewService(repo, nil).ListCategories(context.Background())
	assertErrIs(t, err, errFake)
}

func TestServiceCreateCategory(t *testing.T) {
	tests := []struct {
		name      string
		in        string
		createErr error
		wantErr   error
	}{
		{name: "ok", in: "  数码  "},
		{name: "empty", in: "   ", wantErr: ErrInvalidParam},
		{name: "too long", in: strings.Repeat("分", 65), wantErr: ErrInvalidParam},
		{name: "duplicate", in: "数码", createErr: ErrCategoryExists, wantErr: ErrCategoryExists},
		{name: "repo error", in: "数码", createErr: errFake, wantErr: errFake},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var created *Category
			repo := &fakeRepo{
				createCategory: func(_ context.Context, c *Category) error {
					cp := *c
					created = &cp
					return tt.createErr
				},
			}

			got, err := NewService(repo, nil).CreateCategory(context.Background(), &CreateCategoryReq{Name: tt.in, Sort: 5})
			if tt.wantErr != nil {
				assertErrIs(t, err, tt.wantErr)
				if got != nil {
					t.Fatalf("got = %+v, want nil", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("CreateCategory() error = %v", err)
			}
			if created == nil {
				t.Fatal("repo.CreateCategory was not called")
			}
			if created.Name != "数码" || created.Sort != 5 || created.Status != StatusOnSale {
				t.Fatalf("created = %+v, want trimmed name/default status", created)
			}
			if got == nil || got.Name != "数码" {
				t.Fatalf("got = %+v", got)
			}
		})
	}
}

func TestServiceUpdateCategory_Invalid(t *testing.T) {
	tests := []struct {
		name    string
		req     UpdateCategoryReq
		wantErr error
	}{
		{name: "blank name", req: UpdateCategoryReq{Name: ptrStr("   ")}, wantErr: ErrInvalidParam},
		{name: "name too long", req: UpdateCategoryReq{Name: ptrStr(strings.Repeat("分", 65))}, wantErr: ErrInvalidParam},
		{name: "invalid status", req: UpdateCategoryReq{Status: ptrI8(2)}, wantErr: ErrInvalidParam},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updated := false
			repo := &fakeRepo{
				getCategory: func(context.Context, int64) (*Category, error) {
					return &Category{ID: 1, Name: "数码", Status: StatusOnSale}, nil
				},
				updateCategory: func(context.Context, *Category) error {
					updated = true
					return nil
				},
			}
			_, err := NewService(repo, nil).UpdateCategory(context.Background(), 1, &tt.req)
			assertErrIs(t, err, tt.wantErr)
			if updated {
				t.Fatal("repo.UpdateCategory should not be called")
			}
		})
	}
}

func TestServiceUpdateCategory_NotFound(t *testing.T) {
	repo := &fakeRepo{
		getCategory: func(context.Context, int64) (*Category, error) {
			return nil, ErrNotFound
		},
	}
	_, err := NewService(repo, nil).UpdateCategory(context.Background(), 99, &UpdateCategoryReq{Name: ptrStr("new")})
	assertErrIs(t, err, ErrNotFound)
}

func TestServiceUpdateCategory_OK(t *testing.T) {
	c := &Category{ID: 1, Name: "old", Sort: 1, Status: StatusOnSale}
	var saved *Category
	repo := &fakeRepo{
		getCategory: func(context.Context, int64) (*Category, error) {
			cp := *c
			return &cp, nil
		},
		updateCategory: func(_ context.Context, got *Category) error {
			cp := *got
			saved = &cp
			return nil
		},
	}

	req := &UpdateCategoryReq{
		Name:   ptrStr("  new  "),
		Sort:   ptrInt(9),
		Status: ptrI8(StatusOffSale),
	}
	got, err := NewService(repo, nil).UpdateCategory(context.Background(), 1, req)
	if err != nil {
		t.Fatalf("UpdateCategory() error = %v", err)
	}
	if saved == nil {
		t.Fatal("repo.UpdateCategory was not called")
	}
	if saved.Name != "new" || saved.Sort != 9 || saved.Status != StatusOffSale {
		t.Fatalf("saved = %+v, want normalized values", saved)
	}
	if got.Name != "new" || got.Sort != 9 || got.Status != StatusOffSale {
		t.Fatalf("got = %+v, want normalized values", got)
	}
}

func TestServiceUpdateCategory_Duplicate(t *testing.T) {
	repo := &fakeRepo{
		getCategory: func(context.Context, int64) (*Category, error) {
			return &Category{ID: 1, Name: "old", Status: StatusOnSale}, nil
		},
		updateCategory: func(context.Context, *Category) error {
			return ErrCategoryExists
		},
	}
	_, err := NewService(repo, nil).UpdateCategory(context.Background(), 1, &UpdateCategoryReq{Name: ptrStr("dup")})
	assertErrIs(t, err, ErrCategoryExists)
}

func TestServiceDeleteCategory(t *testing.T) {
	tests := []struct {
		name    string
		repoErr error
		wantErr error
	}{
		{name: "ok"},
		{name: "not found", repoErr: ErrNotFound, wantErr: ErrNotFound},
		{name: "repo error", repoErr: errFake, wantErr: errFake},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepo{
				deleteCategory: func(context.Context, int64) error {
					return tt.repoErr
				},
			}
			err := NewService(repo, nil).DeleteCategory(context.Background(), 1)
			if tt.wantErr == nil {
				if err != nil {
					t.Fatalf("DeleteCategory() error = %v", err)
				}
				return
			}
			assertErrIs(t, err, tt.wantErr)
		})
	}
}
