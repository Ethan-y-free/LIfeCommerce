package payment

import "errors"

var (
	ErrNotFound         = errors.New("payment: not found")
	ErrInvalidParam     = errors.New("payment: invalid param")
	ErrInvalidStatus    = errors.New("payment: invalid status")
	ErrInvalidSignature = errors.New("payment: invalid signature")
	ErrDuplicateEvent   = errors.New("payment: duplicate event")
)
