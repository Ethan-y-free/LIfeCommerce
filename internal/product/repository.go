// internal/product/repository.go
package product

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

// ListProductsReq 商品列表查询参数。
type ListProductsReq struct {
	Page       int    // 默认 1
	PageSize   int    // 默认 20，最大 100
	CategoryID int64  // 0 表示不限
	Keyword    string // 匹配 name / description
	Sort       string // new | price_asc | price_desc
}

type Repository interface {
	ListCategories(ctx context.Context) ([]Category, error)
	GetCategory(ctx context.Context, id int64) (*Category, error)
	CreateCategory(ctx context.Context, c *Category) error
	UpdateCategory(ctx context.Context, c *Category) error
	DeleteCategory(ctx context.Context, id int64) error

	ListProducts(ctx context.Context, q *ListProductsReq) ([]Product, int64, error)
	GetProduct(ctx context.Context, id int64) (*Product, error)
	GetByIDs(ctx context.Context, ids []int64) ([]Product, error)
	CreateProduct(ctx context.Context, p *Product) error
	UpdateProduct(ctx context.Context, id int64, fields map[string]any) error
	DeleteProduct(ctx context.Context, id int64) error
}

type gormRepository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &gormRepository{db: db}
}

// ---------- 分类 ----------

func (r *gormRepository) ListCategories(ctx context.Context) ([]Category, error) {
	var list []Category
	err := r.db.WithContext(ctx).
		Where("status = ?", StatusOnSale).
		Order("sort ASC, id ASC").
		Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	return list, nil
}

func (r *gormRepository) GetCategory(ctx context.Context, id int64) (*Category, error) {
	var c Category
	err := r.db.WithContext(ctx).First(&c, id).Error
	if err != nil {
		return nil, translateErr(err)
	}
	return &c, nil
}

func (r *gormRepository) CreateCategory(ctx context.Context, c *Category) error {
	if err := r.db.WithContext(ctx).Create(c).Error; err != nil {
		if isDuplicateKey(err) {
			return ErrCategoryExists
		}
		return fmt.Errorf("create category: %w", err)
	}
	return nil
}

func (r *gormRepository) UpdateCategory(ctx context.Context, c *Category) error {
	res := r.db.WithContext(ctx).Model(c).Select("*").Omit("id", "created_at").Updates(c)
	if res.Error != nil {
		if isDuplicateKey(res.Error) {
			return ErrCategoryExists
		}
		return fmt.Errorf("update category: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(c).Count(&count).Error; err != nil {
			return fmt.Errorf("check category: %w", err)
		}
		if count == 0 {
			return ErrNotFound
		}
	}
	return nil
}

// DeleteCategory 软删除：status 置 0，避免商品分类悬空。
func (r *gormRepository) DeleteCategory(ctx context.Context, id int64) error {
	res := r.db.WithContext(ctx).
		Model(&Category{}).
		Where("id = ?", id).
		Update("status", StatusOffSale)
	if res.Error != nil {
		return fmt.Errorf("delete category: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- 商品 ----------

// ListProducts 返回分页商品列表和总数，只查在售商品。
func (r *gormRepository) ListProducts(ctx context.Context, q *ListProductsReq) ([]Product, int64, error) {
	// 默认值
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 {
		q.PageSize = 20
	}
	if q.PageSize > 100 {
		q.PageSize = 100
	}

	base := r.db.WithContext(ctx).Model(&Product{}).Where("status = ?", StatusOnSale)

	if q.CategoryID > 0 {
		base = base.Where("category_id = ?", q.CategoryID)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + escapeLike(kw) + "%"
		base = base.Where("(name LIKE ? ESCAPE '\\\\' OR description LIKE ? ESCAPE '\\\\')", like, like)
	}

	// 总数
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count products: %w", err)
	}
	if total == 0 {
		return []Product{}, 0, nil
	}

	// 排序白名单，绝不拼接用户输入
	orderBy := "id DESC"
	switch q.Sort {
	case "price_asc":
		orderBy = "price_cents ASC, id DESC"
	case "price_desc":
		orderBy = "price_cents DESC, id DESC"
	case "new", "":
		orderBy = "id DESC"
	}

	offset := (q.Page - 1) * q.PageSize
	var list []Product
	err := base.Order(orderBy).Offset(offset).Limit(q.PageSize).Find(&list).Error
	if err != nil {
		return nil, 0, fmt.Errorf("list products: %w", err)
	}
	return list, total, nil
}

func (r *gormRepository) GetProduct(ctx context.Context, id int64) (*Product, error) {
	var p Product
	err := r.db.WithContext(ctx).First(&p, id).Error
	if err != nil {
		return nil, translateErr(err)
	}
	return &p, nil
}

// GetByIDs 批量按 ID 查商品。
func (r *gormRepository) GetByIDs(ctx context.Context, ids []int64) ([]Product, error) {
	if len(ids) == 0 {
		return []Product{}, nil
	}
	var list []Product
	err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&list).Error
	if err != nil {
		return nil, fmt.Errorf("get products by ids: %w", err)
	}
	return list, nil
}

func (r *gormRepository) CreateProduct(ctx context.Context, p *Product) error {
	if err := r.db.WithContext(ctx).Create(p).Error; err != nil {
		return fmt.Errorf("create product: %w", err)
	}
	return nil
}

func (r *gormRepository) UpdateProduct(ctx context.Context, id int64, fields map[string]any) error {
	// 白名单过滤，防止写入非预期列
	allowed := map[string]bool{
		"category_id": true,
		"name":        true,
		"description": true,
		"price_cents": true,
		"stock":       true,
		"status":      true,
		"image_url":   true,
	}
	updates := make(map[string]any, len(fields))
	for k, v := range fields {
		if allowed[k] {
			updates[k] = v
		}
	}
	if len(updates) == 0 {
		return nil
	}

	res := r.db.WithContext(ctx).Model(&Product{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		return fmt.Errorf("update product: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		var count int64
		if err := r.db.WithContext(ctx).Model(&Product{}).Where("id = ?", id).Count(&count).Error; err != nil {
			return fmt.Errorf("check product: %w", err)
		}
		if count == 0 {
			return ErrNotFound
		}
	}
	return nil
}

// DeleteProduct 软删除：status 置 0。
func (r *gormRepository) DeleteProduct(ctx context.Context, id int64) error {
	res := r.db.WithContext(ctx).
		Model(&Product{}).
		Where("id = ?", id).
		Update("status", StatusOffSale)
	if res.Error != nil {
		return fmt.Errorf("delete product: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- 辅助 ----------

func translateErr(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

// isDuplicateKey 判断是否命中 MySQL 唯一索引冲突（错误码 1062）。
func isDuplicateKey(err error) bool {
	var me *mysql.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "%", "\\%")
	s = strings.ReplaceAll(s, "_", "\\_")
	return s
}
