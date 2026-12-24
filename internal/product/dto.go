// internal/product/dto.go
package product

import "time"

// CategoryResp 分类响应。
type CategoryResp struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Sort      int    `json:"sort"`
	Status    int8   `json:"status"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// ProductResp 商品响应。
type ProductResp struct {
	ID          int64         `json:"id"`
	CategoryID  int64         `json:"category_id"`
	Category    *CategoryResp `json:"category,omitempty"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	PriceCents  int64         `json:"price_cents"`
	Stock       int           `json:"stock"`
	Status      int8          `json:"status"`
	ImageURL    string        `json:"image_url"`
	CreatedAt   string        `json:"created_at"`
	UpdatedAt   string        `json:"updated_at"`
}

// ListProductsResp 商品列表响应。
type ListProductsResp struct {
	Items    []ProductResp `json:"items"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
	Total    int64         `json:"total"`
}

// ---------- 分类请求 ----------

type CreateCategoryReq struct {
	Name string `json:"name" binding:"required,max=64"`
	Sort int    `json:"sort"`
}

type UpdateCategoryReq struct {
	Name   *string `json:"name" binding:"omitempty,max=64"`
	Sort   *int    `json:"sort"`
	Status *int8   `json:"status"`
}

// ---------- 商品请求 ----------

type CreateProductReq struct {
	CategoryID  int64  `json:"category_id" binding:"required"`
	Name        string `json:"name" binding:"required,max=128"`
	Description string `json:"description"`
	PriceCents  int64  `json:"price_cents" binding:"required,min=1"`
	Stock       int    `json:"stock" binding:"gte=0"`
	ImageURL    string `json:"image_url" binding:"omitempty,max=512"`
}

// UpdateProductReq 用指针字段支持部分更新：nil 表示不更新。
type UpdateProductReq struct {
	CategoryID  *int64  `json:"category_id"`
	Name        *string `json:"name" binding:"omitempty,max=128"`
	Description *string `json:"description"`
	PriceCents  *int64  `json:"price_cents" binding:"omitempty,min=1"`
	Stock       *int    `json:"stock" binding:"omitempty,gte=0"`
	Status      *int8   `json:"status"`
	ImageURL    *string `json:"image_url" binding:"omitempty,max=512"`
}

// ---------- 响应转换 ----------

// ToCategoryResp 把分类实体转成响应结构。
func ToCategoryResp(c *Category) CategoryResp {
	return CategoryResp{
		ID:        c.ID,
		Name:      c.Name,
		Sort:      c.Sort,
		Status:    c.Status,
		CreatedAt: c.CreatedAt.Format(time.RFC3339),
		UpdatedAt: c.UpdatedAt.Format(time.RFC3339),
	}
}

// ToProductResp 把商品实体转成响应结构。
func ToProductResp(p *Product) ProductResp {
	return ProductResp{
		ID:          p.ID,
		CategoryID:  p.CategoryID,
		Name:        p.Name,
		Description: p.Description,
		PriceCents:  p.PriceCents,
		Stock:       p.Stock,
		Status:      p.Status,
		ImageURL:    p.ImageURL,
		CreatedAt:   p.CreatedAt.Format(time.RFC3339),
		UpdatedAt:   p.UpdatedAt.Format(time.RFC3339),
	}
}

// ToUpdateFields 把部分更新请求转成列名到值的映射，nil 字段跳过。
func ToUpdateFields(req *UpdateProductReq) map[string]any {
	fields := make(map[string]any)
	if req.CategoryID != nil {
		fields["category_id"] = *req.CategoryID
	}
	if req.Name != nil {
		fields["name"] = *req.Name
	}
	if req.Description != nil {
		fields["description"] = *req.Description
	}
	if req.PriceCents != nil {
		fields["price_cents"] = *req.PriceCents
	}
	if req.Stock != nil {
		fields["stock"] = *req.Stock
	}
	if req.Status != nil {
		fields["status"] = *req.Status
	}
	if req.ImageURL != nil {
		fields["image_url"] = *req.ImageURL
	}
	return fields
}
