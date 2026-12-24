// internal/user/service.go
package user

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/Ethan-y-free/shop-go/pkg/jwt"
	"golang.org/x/crypto/bcrypt"
)

type Service struct {
	repo       Repository
	tokens     *jwt.Manager
	bcryptCost int
}

func NewService(repo Repository, tokens *jwt.Manager, bcryptCost int) *Service {
	return &Service{
		repo:       repo,
		tokens:     tokens,
		bcryptCost: bcryptCost,
	}
}

func normalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	addr, err := mail.ParseAddress(email)
	if err != nil {
		return "", fmt.Errorf("%w: invalid email %q", ErrInvalidParam, email)
	}
	return strings.ToLower(addr.Address), nil
}

func (s *Service) Register(ctx context.Context, req *RegisterReq) (*AuthResp, error) {
	email, err := normalizeEmail(req.Email)
	if err != nil {
		return nil, err
	}
	if len(email) > 128 {
		return nil, fmt.Errorf("%w: email too long", ErrInvalidParam)
	}

	if len(req.Password) < 8 {
		return nil, fmt.Errorf("%w: password too short", ErrInvalidParam)
	}
	if len(req.Password) > 64 {
		return nil, fmt.Errorf("%w: password too long", ErrInvalidParam)
	}

	nickname := strings.TrimSpace(req.Nickname)
	if utf8.RuneCountInString(nickname) > 64 {
		return nil, fmt.Errorf("%w: nickname too long", ErrInvalidParam)
	}

	_, err = s.repo.GetByEmail(ctx, email)
	if err == nil {
		return nil, ErrEmailExists
	}
	if !errors.Is(err, ErrNotFound) {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), s.bcryptCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	u := &User{
		Email:        email,
		PasswordHash: string(hash),
		Nickname:     nickname,
		Role:         RoleUser,
		Status:       StatusActive,
	}
	if err := s.repo.Create(ctx, u); err != nil {
		if errors.Is(err, ErrEmailExists) {
			return nil, ErrEmailExists
		}
		return nil, err
	}

	pair, err := s.tokens.Issue(ctx, u.ID, u.Role)
	if err != nil {
		return nil, fmt.Errorf("issue token: %w", err)
	}
	return toAuthResp(u, pair), nil
}

func (s *Service) Login(ctx context.Context, req *LoginReq) (*AuthResp, error) {
	email, err := normalizeEmail(req.Email)
	if err != nil {
		// 登录不暴露"邮箱格式不对/不存在"，统一按凭证错误处理。
		return nil, ErrInvalidCredentials
	}

	u, err := s.repo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
		return nil, ErrInvalidCredentials
	}

	if u.Status != StatusActive {
		return nil, ErrInactive
	}

	pair, err := s.tokens.Issue(ctx, u.ID, u.Role)
	if err != nil {
		return nil, fmt.Errorf("issue token: %w", err)
	}
	return toAuthResp(u, pair), nil
}

// Refresh 用一次性 refresh token 换新的一对令牌（旋转）。
func (s *Service) Refresh(ctx context.Context, refreshToken string) (*AuthResp, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return nil, ErrInvalidToken
	}
	claims, err := s.tokens.ConsumeRefresh(ctx, refreshToken)
	if err != nil {
		return nil, ErrInvalidToken
	}

	u, err := s.repo.GetByID(ctx, claims.UserID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrInvalidToken
		}
		return nil, err
	}
	if u.Status != StatusActive {
		return nil, ErrInactive
	}

	pair, err := s.tokens.Issue(ctx, u.ID, u.Role)
	if err != nil {
		return nil, fmt.Errorf("issue token: %w", err)
	}
	return toAuthResp(u, pair), nil
}

// Logout 撤销当前 access token 与 refresh token。
func (s *Service) Logout(ctx context.Context, accessToken, refreshToken string) error {
	if err := s.tokens.Logout(ctx, accessToken, refreshToken); err != nil {
		return fmt.Errorf("logout: %w", err)
	}
	return nil
}

func (s *Service) Me(ctx context.Context, id int64) (*UserResp, error) {
	u, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	resp := ToUserResp(u)
	return &resp, nil
}
