package product

import "errors"

var (
	// ErrInvalidParam 表示请求参数不合法。
	ErrInvalidParam = errors.New("product: invalid param")
	// ErrCategoryExists 表示分类名已存在，由数据库唯一索引兜底。
	ErrCategoryExists = errors.New("product: category already exists")
	// ErrNotFound 表示记录不存在。
	ErrNotFound = errors.New("product: not found")
	// ErrInsufficientStock 表示条件扣减库存时库存不足。
	ErrInsufficientStock = errors.New("product: insufficient stock")
)
