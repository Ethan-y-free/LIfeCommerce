package coupon

import "errors"

var (
	ErrNotFound       = errors.New("coupon: not found")
	ErrInvalidParam   = errors.New("coupon: invalid param")
	ErrCouponExists   = errors.New("coupon: code already exists")
	ErrAlreadyClaimed = errors.New("coupon: already claimed")
	ErrUnavailable    = errors.New("coupon: unavailable")
)
