package user

import (
	"time"

	"github.com/Ethan-y-free/shop-go/pkg/jwt"
)

type RegisterReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Nickname string `json:"nickname"`
}

type LoginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type RefreshReq struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type LogoutReq struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type AuthResp struct {
	AccessToken      string   `json:"access_token"`
	RefreshToken     string   `json:"refresh_token"`
	ExpiresIn        int64    `json:"access_expires_in"`
	RefreshExpiresIn int64    `json:"refresh_expires_in"`
	User             UserResp `json:"user"`
}

type UserResp struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Nickname  string    `json:"nickname"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

func ToUserResp(u *User) UserResp {
	if u == nil {
		return UserResp{}
	}
	return UserResp{
		ID:        u.ID,
		Email:     u.Email,
		Nickname:  u.Nickname,
		Role:      u.Role,
		CreatedAt: u.CreatedAt,
	}
}

func toAuthResp(u *User, pair *jwt.Pair) *AuthResp {
	return &AuthResp{
		AccessToken:      pair.AccessToken,
		RefreshToken:     pair.RefreshToken,
		ExpiresIn:        pair.AccessExpiresIn,
		RefreshExpiresIn: pair.RefreshExpiresIn,
		User:             ToUserResp(u),
	}
}
