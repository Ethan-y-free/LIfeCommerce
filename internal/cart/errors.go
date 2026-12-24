package cart

import "errors"

var (
	ErrInvalidParam      = errors.New("cart: invalid param")
	ErrNotFound          = errors.New("cart: not found")
	ErrInsufficientStock = errors.New("cart: insufficient stock")
)
