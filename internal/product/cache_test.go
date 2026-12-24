package product

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeCacheEntry struct {
	value string
	ttl   time.Duration
}

type fakeSetCall struct {
	key   string
	value string
	ttl   time.Duration
}

// fakeCache 是线程安全的内存缓存，用来验证 service 的缓存逻辑。
type fakeCache struct {
	mu        sync.Mutex
	data      map[string]fakeCacheEntry
	getErr    error
	setErr    error
	delErr    error
	incrErr   error
	getCalls  int
	setCalls  []fakeSetCall
	delCalls  []string
	incrCalls int
}

func newFakeCache() *fakeCache {
	return &fakeCache{data: make(map[string]fakeCacheEntry)}
}

func (f *fakeCache) Get(_ context.Context, key string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.getCalls++
	if f.getErr != nil {
		return "", false, f.getErr
	}
	e, ok := f.data[key]
	if !ok {
		return "", false, nil
	}
	return e.value, true, nil
}

func (f *fakeCache) Set(_ context.Context, key, value string, ttl time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.setCalls = append(f.setCalls, fakeSetCall{key: key, value: value, ttl: ttl})
	if f.setErr != nil {
		return f.setErr
	}
	f.data[key] = fakeCacheEntry{value: value, ttl: ttl}
	return nil
}

func (f *fakeCache) Del(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.delCalls = append(f.delCalls, key)
	if f.delErr != nil {
		return f.delErr
	}
	delete(f.data, key)
	return nil
}

func (f *fakeCache) Incr(_ context.Context, key string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.incrCalls++
	if f.incrErr != nil {
		return 0, f.incrErr
	}
	var n int64
	if e, ok := f.data[key]; ok {
		n, _ = strconv.ParseInt(e.value, 10, 64)
	}
	n++
	f.data[key] = fakeCacheEntry{value: strconv.FormatInt(n, 10)}
	return n, nil
}

func (f *fakeCache) getCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.getCalls
}

func (f *fakeCache) setCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.setCalls)
}

func (f *fakeCache) incrCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.incrCalls
}

func (f *fakeCache) entry(key string) (fakeCacheEntry, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	e, ok := f.data[key]
	return e, ok
}

func (f *fakeCache) put(key, value string, ttl time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.data[key] = fakeCacheEntry{value: value, ttl: ttl}
}

func (f *fakeCache) hasDel(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, k := range f.delCalls {
		if k == key {
			return true
		}
	}
	return false
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return string(b)
}

// ---------- 详情缓存 ----------

func TestGetProduct_CacheHit(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	p := newTestProduct(now)
	resp := ToProductResp(p)

	t.Run("normal value", func(t *testing.T) {
		fc := newFakeCache()
		fc.put(productDetailKey(p.ID), mustJSON(t, resp), time.Minute)
		repo := &fakeRepo{
			getProduct: func(context.Context, int64) (*Product, error) {
				t.Fatal("repo.GetProduct should not be called on cache hit")
				return nil, nil
			},
		}

		got, err := NewService(repo, fc).GetProduct(context.Background(), p.ID)
		if err != nil {
			t.Fatalf("GetProduct() error = %v", err)
		}
		if got.ID != p.ID || got.Name != p.Name || got.PriceCents != p.PriceCents {
			t.Fatalf("got = %+v, want cached product %+v", got, resp)
		}
	})

	t.Run("sentinel", func(t *testing.T) {
		fc := newFakeCache()
		fc.put(productDetailKey(999), nilSentinel, sentinelCacheTTL)
		repo := &fakeRepo{
			getProduct: func(context.Context, int64) (*Product, error) {
				t.Fatal("repo.GetProduct should not be called on sentinel hit")
				return nil, nil
			},
		}

		_, err := NewService(repo, fc).GetProduct(context.Background(), 999)
		assertErrIs(t, err, ErrNotFound)
	})
}

func TestGetProduct_CacheMissWritesCache(t *testing.T) {
	p := newTestProduct(time.Now())
	repoCalls := 0
	repo := &fakeRepo{
		getProduct: func(context.Context, int64) (*Product, error) {
			repoCalls++
			cp := *p
			return &cp, nil
		},
	}
	fc := newFakeCache()
	svc := NewService(repo, fc)

	got, err := svc.GetProduct(context.Background(), p.ID)
	if err != nil {
		t.Fatalf("GetProduct() error = %v", err)
	}
	if repoCalls != 1 {
		t.Fatalf("repo calls = %d, want 1", repoCalls)
	}
	if got.Name != p.Name {
		t.Fatalf("got = %+v, want product %+v", got, p)
	}

	e, ok := fc.entry(productDetailKey(p.ID))
	if !ok {
		t.Fatal("detail cache was not written")
	}
	if e.ttl < detailCacheTTL || e.ttl >= detailCacheTTL+detailCacheTTLJitter {
		t.Errorf("ttl = %v, want in [%v, %v)", e.ttl, detailCacheTTL, detailCacheTTL+detailCacheTTLJitter)
	}
	var cached ProductResp
	if err := json.Unmarshal([]byte(e.value), &cached); err != nil {
		t.Fatalf("cached value is not valid JSON: %v", err)
	}
	if cached.ID != p.ID || cached.Name != p.Name {
		t.Fatalf("cached = %+v, want %+v", cached, ToProductResp(p))
	}

	got2, err := svc.GetProduct(context.Background(), p.ID)
	if err != nil {
		t.Fatalf("second GetProduct() error = %v", err)
	}
	if repoCalls != 1 {
		t.Fatalf("repo calls = %d, want 1 (second call should hit cache)", repoCalls)
	}
	if got2.ID != p.ID {
		t.Fatalf("got2 = %+v", got2)
	}
}

func TestGetProduct_NotFoundWritesSentinel(t *testing.T) {
	tests := []struct {
		name    string
		repoErr error
		status  int8
	}{
		{name: "repo not found", repoErr: ErrNotFound},
		{name: "off sale", status: StatusOffSale},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoCalls := 0
			repo := &fakeRepo{
				getProduct: func(context.Context, int64) (*Product, error) {
					repoCalls++
					if tt.repoErr != nil {
						return nil, tt.repoErr
					}
					p := newTestProduct(time.Now())
					p.Status = tt.status
					return p, nil
				},
			}
			fc := newFakeCache()
			svc := NewService(repo, fc)
			const id = 42

			_, err := svc.GetProduct(context.Background(), id)
			assertErrIs(t, err, ErrNotFound)

			e, ok := fc.entry(productDetailKey(id))
			if !ok {
				t.Fatal("sentinel was not written")
			}
			if e.value != nilSentinel {
				t.Errorf("sentinel value = %q, want %q", e.value, nilSentinel)
			}
			if e.ttl != sentinelCacheTTL {
				t.Errorf("sentinel ttl = %v, want %v", e.ttl, sentinelCacheTTL)
			}

			_, err = svc.GetProduct(context.Background(), id)
			assertErrIs(t, err, ErrNotFound)
			if repoCalls != 1 {
				t.Errorf("repo calls = %d, want 1 (second call should hit sentinel)", repoCalls)
			}
		})
	}
}

func TestGetProduct_CacheErrorsFallBackToDB(t *testing.T) {
	t.Run("get error", func(t *testing.T) {
		repo := &fakeRepo{
			getProduct: func(context.Context, int64) (*Product, error) {
				return newTestProduct(time.Now()), nil
			},
		}
		fc := newFakeCache()
		fc.getErr = errFake

		got, err := NewService(repo, fc).GetProduct(context.Background(), 7)
		if err != nil {
			t.Fatalf("GetProduct() error = %v", err)
		}
		if got.ID != 7 {
			t.Fatalf("got = %+v", got)
		}
	})

	t.Run("set error", func(t *testing.T) {
		repo := &fakeRepo{
			getProduct: func(context.Context, int64) (*Product, error) {
				return newTestProduct(time.Now()), nil
			},
		}
		fc := newFakeCache()
		fc.setErr = errFake

		got, err := NewService(repo, fc).GetProduct(context.Background(), 7)
		if err != nil {
			t.Fatalf("GetProduct() error = %v", err)
		}
		if got.ID != 7 {
			t.Fatalf("got = %+v", got)
		}
	})

	t.Run("corrupt cache value", func(t *testing.T) {
		repoCalls := 0
		repo := &fakeRepo{
			getProduct: func(context.Context, int64) (*Product, error) {
				repoCalls++
				return newTestProduct(time.Now()), nil
			},
		}
		fc := newFakeCache()
		fc.put(productDetailKey(7), "not-json", time.Minute)

		got, err := NewService(repo, fc).GetProduct(context.Background(), 7)
		if err != nil {
			t.Fatalf("GetProduct() error = %v", err)
		}
		if repoCalls != 1 {
			t.Fatalf("repo calls = %d, want 1", repoCalls)
		}
		if got.ID != 7 {
			t.Fatalf("got = %+v", got)
		}
	})
}

func TestGetProduct_Singleflight(t *testing.T) {
	const n = 20

	var calls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once

	repo := &fakeRepo{
		getProduct: func(context.Context, int64) (*Product, error) {
			calls.Add(1)
			once.Do(func() { close(started) })
			<-release
			return newTestProduct(time.Now()), nil
		},
	}
	fc := newFakeCache()
	svc := NewService(repo, fc)

	begin := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-begin
			_, err := svc.GetProduct(context.Background(), 7)
			errs <- err
		}()
	}
	close(begin)

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("repo.GetProduct was not called")
	}

	deadline := time.Now().Add(2 * time.Second)
	for fc.getCount() < n && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if fc.getCount() < n {
		t.Fatalf("outer cache Get calls = %d, want at least %d", fc.getCount(), n)
	}
	// 给其余 goroutine 一点时间进入 singleflight 等待。
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("GetProduct() error = %v", err)
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("repo.GetProduct calls = %d, want 1", got)
	}
}

// ---------- 列表缓存 ----------

func TestIsListCacheable(t *testing.T) {
	tests := []struct {
		name string
		req  ListProductsReq
		want bool
	}{
		{name: "default", req: ListProductsReq{Page: 1, PageSize: 20}, want: true},
		{name: "page 5 boundary", req: ListProductsReq{Page: 5, PageSize: 20}, want: true},
		{name: "page 6", req: ListProductsReq{Page: 6, PageSize: 20}, want: false},
		{name: "page 0", req: ListProductsReq{Page: 0, PageSize: 20}, want: false},
		{name: "page size 10", req: ListProductsReq{Page: 1, PageSize: 10}, want: false},
		{name: "keyword", req: ListProductsReq{Page: 1, PageSize: 20, Keyword: "phone"}, want: false},
		{name: "whitespace keyword", req: ListProductsReq{Page: 1, PageSize: 20, Keyword: "   "}, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isListCacheable(&tt.req); got != tt.want {
				t.Fatalf("isListCacheable() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestListProducts_CacheMissThenHit(t *testing.T) {
	p := newTestProduct(time.Now())
	repoCalls := 0
	var gotReq *ListProductsReq
	repo := &fakeRepo{
		listProducts: func(_ context.Context, q *ListProductsReq) ([]Product, int64, error) {
			repoCalls++
			cp := *q
			gotReq = &cp
			return []Product{*p}, 1, nil
		},
	}
	fc := newFakeCache()
	svc := NewService(repo, fc)

	got, err := svc.ListProducts(context.Background(), &ListProductsReq{})
	if err != nil {
		t.Fatalf("ListProducts() error = %v", err)
	}
	if repoCalls != 1 {
		t.Fatalf("repo calls = %d, want 1", repoCalls)
	}
	if gotReq.Page != 1 || gotReq.PageSize != 20 || gotReq.Sort != "new" {
		t.Fatalf("repo got page=%d size=%d sort=%q", gotReq.Page, gotReq.PageSize, gotReq.Sort)
	}
	if got.Total != 1 || len(got.Items) != 1 || got.Items[0].ID != p.ID {
		t.Fatalf("got = %+v", got)
	}

	const key = "product:list:v1:p1:s20:c0:new"
	e, ok := fc.entry(key)
	if !ok {
		t.Fatalf("list cache key %q was not written", key)
	}
	if e.ttl < listCacheTTL || e.ttl >= listCacheTTL+listCacheTTLJitter {
		t.Errorf("ttl = %v, want in [%v, %v)", e.ttl, listCacheTTL, listCacheTTL+listCacheTTLJitter)
	}
	var cached ListProductsResp
	if err := json.Unmarshal([]byte(e.value), &cached); err != nil {
		t.Fatalf("cached list is not valid JSON: %v", err)
	}
	if cached.Total != 1 || len(cached.Items) != 1 || cached.Items[0].ID != p.ID {
		t.Fatalf("cached = %+v", cached)
	}

	got2, err := svc.ListProducts(context.Background(), &ListProductsReq{})
	if err != nil {
		t.Fatalf("second ListProducts() error = %v", err)
	}
	if repoCalls != 1 {
		t.Fatalf("repo calls = %d, want 1 (second call should hit cache)", repoCalls)
	}
	if got2.Total != 1 || len(got2.Items) != 1 {
		t.Fatalf("got2 = %+v", got2)
	}
}

func TestListProducts_UncacheableQueriesSkipCache(t *testing.T) {
	tests := []struct {
		name string
		req  ListProductsReq
	}{
		{name: "keyword", req: ListProductsReq{Keyword: "phone"}},
		{name: "page too deep", req: ListProductsReq{Page: 6}},
		{name: "non-default page size", req: ListProductsReq{PageSize: 10}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoCalls := 0
			repo := &fakeRepo{
				listProducts: func(context.Context, *ListProductsReq) ([]Product, int64, error) {
					repoCalls++
					return nil, 0, nil
				},
			}
			fc := newFakeCache()
			svc := NewService(repo, fc)

			req1 := tt.req
			if _, err := svc.ListProducts(context.Background(), &req1); err != nil {
				t.Fatalf("first ListProducts() error = %v", err)
			}
			req2 := tt.req
			if _, err := svc.ListProducts(context.Background(), &req2); err != nil {
				t.Fatalf("second ListProducts() error = %v", err)
			}

			if repoCalls != 2 {
				t.Fatalf("repo calls = %d, want 2", repoCalls)
			}
			if fc.getCount() != 0 || fc.setCount() != 0 || fc.incrCount() != 0 {
				t.Fatalf("cache should not be touched: get=%d set=%d incr=%d",
					fc.getCount(), fc.setCount(), fc.incrCount())
			}
		})
	}
}

func TestListProducts_VersionInvalidation(t *testing.T) {
	fc := newFakeCache()
	fc.put(productListVersionKey, "3", 0)
	stale := ListProductsResp{Page: 1, PageSize: 20, Total: 999, Items: []ProductResp{}}
	fc.put("product:list:v3:p1:s20:c0:new", mustJSON(t, stale), time.Minute)

	fresh := newTestProduct(time.Now())
	repoCalls := 0
	repo := &fakeRepo{
		deleteProduct: func(context.Context, int64) error { return nil },
		listProducts: func(context.Context, *ListProductsReq) ([]Product, int64, error) {
			repoCalls++
			return []Product{*fresh}, 1, nil
		},
	}
	svc := NewService(repo, fc)

	if err := svc.DeleteProduct(context.Background(), 99); err != nil {
		t.Fatalf("DeleteProduct() error = %v", err)
	}

	resp, err := svc.ListProducts(context.Background(), &ListProductsReq{})
	if err != nil {
		t.Fatalf("ListProducts() error = %v", err)
	}
	if repoCalls != 1 || resp.Total != 1 {
		t.Fatalf("repoCalls=%d total=%d, want 1 and 1 (stale v3 key must be ignored)", repoCalls, resp.Total)
	}
	if _, ok := fc.entry("product:list:v4:p1:s20:c0:new"); !ok {
		t.Fatal("new version list key was not cached")
	}
	if _, ok := fc.entry("product:list:v3:p1:s20:c0:new"); !ok {
		t.Fatal("old v3 key should remain until TTL expires")
	}
}

func TestListProducts_CacheErrorsFallBackToDB(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*fakeCache)
	}{
		{name: "get error", setup: func(fc *fakeCache) { fc.getErr = errFake }},
		{name: "incr error when version missing", setup: func(fc *fakeCache) { fc.incrErr = errFake }},
		{name: "set error", setup: func(fc *fakeCache) { fc.setErr = errFake }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := newFakeCache()
			tt.setup(fc)

			repoCalls := 0
			repo := &fakeRepo{
				listProducts: func(context.Context, *ListProductsReq) ([]Product, int64, error) {
					repoCalls++
					return []Product{*newTestProduct(time.Now())}, 1, nil
				},
			}

			resp, err := NewService(repo, fc).ListProducts(context.Background(), &ListProductsReq{})
			if err != nil {
				t.Fatalf("ListProducts() error = %v", err)
			}
			if repoCalls != 1 || resp.Total != 1 {
				t.Fatalf("repoCalls=%d total=%d, want 1 and 1", repoCalls, resp.Total)
			}
		})
	}
}

// ---------- 写操作失效 ----------

func TestProductMutationsInvalidateCaches(t *testing.T) {
	t.Run("create deletes detail, bumps list version", func(t *testing.T) {
		fc := newFakeCache()
		fc.put(productListVersionKey, "1", 0)
		fc.put(productDetailKey(10), nilSentinel, time.Minute)

		repo := &fakeRepo{
			getCategory: func(context.Context, int64) (*Category, error) {
				return &Category{ID: 2, Status: StatusOnSale}, nil
			},
			createProduct: func(_ context.Context, p *Product) error {
				p.ID = 10
				return nil
			},
		}
		svc := NewService(repo, fc)

		_, err := svc.CreateProduct(context.Background(), &CreateProductReq{
			CategoryID: 2, Name: "phone", PriceCents: 100, Stock: 1,
		})
		if err != nil {
			t.Fatalf("CreateProduct() error = %v", err)
		}
		if !fc.hasDel(productDetailKey(10)) {
			t.Fatal("detail cache was not deleted on create")
		}
		e, ok := fc.entry(productListVersionKey)
		if !ok || e.value != "2" {
			t.Fatalf("list version = %q (ok=%v), want 2", e.value, ok)
		}
	})

	t.Run("update deletes detail, bumps list version", func(t *testing.T) {
		fc := newFakeCache()
		fc.put(productListVersionKey, "1", 0)
		cur := newTestProduct(time.Now())

		repo := &fakeRepo{
			getProduct: func(context.Context, int64) (*Product, error) {
				cp := *cur
				return &cp, nil
			},
			updateProduct: func(context.Context, int64, map[string]any) error {
				return nil
			},
		}
		svc := NewService(repo, fc)

		_, err := svc.UpdateProduct(context.Background(), cur.ID, &UpdateProductReq{Name: ptrStr("new")})
		if err != nil {
			t.Fatalf("UpdateProduct() error = %v", err)
		}
		if !fc.hasDel(productDetailKey(cur.ID)) {
			t.Fatal("detail cache was not deleted on update")
		}
		e, ok := fc.entry(productListVersionKey)
		if !ok || e.value != "2" {
			t.Fatalf("list version = %q (ok=%v), want 2", e.value, ok)
		}
	})

	t.Run("delete deletes detail, bumps list version", func(t *testing.T) {
		fc := newFakeCache()
		fc.put(productListVersionKey, "1", 0)

		repo := &fakeRepo{
			deleteProduct: func(context.Context, int64) error { return nil },
		}
		svc := NewService(repo, fc)

		if err := svc.DeleteProduct(context.Background(), 7); err != nil {
			t.Fatalf("DeleteProduct() error = %v", err)
		}
		if !fc.hasDel(productDetailKey(7)) {
			t.Fatal("detail cache was not deleted on delete")
		}
		e, ok := fc.entry(productListVersionKey)
		if !ok || e.value != "2" {
			t.Fatalf("list version = %q (ok=%v), want 2", e.value, ok)
		}
	})

	t.Run("cache errors do not fail mutation", func(t *testing.T) {
		fc := newFakeCache()
		fc.delErr = errFake
		fc.incrErr = errFake

		repo := &fakeRepo{
			deleteProduct: func(context.Context, int64) error { return nil },
		}
		err := NewService(repo, fc).DeleteProduct(context.Background(), 7)
		if err != nil {
			t.Fatalf("DeleteProduct() should succeed when cache fails, got %v", err)
		}
	})
}

func TestServiceInvalidateProducts(t *testing.T) {
	fc := newFakeCache()
	fc.put(productDetailKey(1), `{"id":1}`, time.Minute)
	fc.put(productDetailKey(2), `{"id":2}`, time.Minute)
	fc.put(productListVersionKey, "1", 0)

	svc := NewService(&fakeRepo{}, fc)
	svc.InvalidateProducts(context.Background(), 1, 2)

	if !fc.hasDel(productDetailKey(1)) || !fc.hasDel(productDetailKey(2)) {
		t.Fatalf("detail keys were not deleted: %v", fc.delCalls)
	}
	e, ok := fc.entry(productListVersionKey)
	if !ok || e.value != "2" {
		t.Fatalf("list version = %q (ok=%v), want 2", e.value, ok)
	}
}

func TestListProducts_VersionMissingInitializes(t *testing.T) {
	fc := newFakeCache()
	repo := &fakeRepo{
		listProducts: func(context.Context, *ListProductsReq) ([]Product, int64, error) {
			return nil, 0, nil
		},
	}
	svc := NewService(repo, fc)

	if _, err := svc.ListProducts(context.Background(), &ListProductsReq{}); err != nil {
		t.Fatalf("ListProducts() error = %v", err)
	}
	e, ok := fc.entry(productListVersionKey)
	if !ok || e.value != "1" {
		t.Fatalf("list version = %q (ok=%v), want 1", e.value, ok)
	}
}
