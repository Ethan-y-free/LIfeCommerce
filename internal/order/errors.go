package order

import "errors"

var (
	ErrNotFound          = errors.New("order: not found")
	ErrInvalidParam      = errors.New("order: invalid param")
	ErrInvalidStatus     = errors.New("order: invalid status")
	ErrOrderCancelled    = errors.New("order: cancelled")
	ErrInsufficientStock = errors.New("order: insufficient stock")
	ErrCouponUnavailable = errors.New("order: coupon unavailable")
)
