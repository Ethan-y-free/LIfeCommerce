package user

import "errors"

var (
	ErrNotFound           = errors.New("user: not found")
	ErrEmailExists        = errors.New("user: email already exists")
	ErrInvalidParam       = errors.New("user: invalid param")
	ErrInvalidCredentials = errors.New("user: invalid credentials")
	ErrInactive           = errors.New("user: inactive")
	ErrInvalidToken       = errors.New("user: invalid token")
)
