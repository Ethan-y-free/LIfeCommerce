// Package jwt 负责签发/校验 JWT，并借助 Redis 实现 refresh 白名单与 access 黑名单。
//
// 设计要点：
//   - access token 无状态，登出后进黑名单（TTL = 剩余有效期）；
//   - refresh token 一次性使用，刷新即旋转（旧 jti 用 GETDEL 原子消费）；
//   - 改密码/封号场景可记录全局撤销时间点，签发时间早于该点的令牌全部失效。
package jwt

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Ethan-y-free/shop-go/pkg/cache"
	jwtlib "github.com/golang-jwt/jwt/v5"
)

const (
	TypeAccess  = "access"
	TypeRefresh = "refresh"

	refreshKeyPrefix = "auth:refresh:"
	blacklistPrefix  = "auth:black:"
	revokeAtPrefix   = "auth:revoke:"
)

var ErrInvalidToken = errors.New("jwt: invalid token")

type Claims struct {
	UserID    int64  `json:"uid"`
	Role      string `json:"role"`
	TokenType string `json:"typ"`
	jwtlib.RegisteredClaims
}

type Pair struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	AccessExpiresIn  int64  `json:"access_expires_in"`  // 秒
	RefreshExpiresIn int64  `json:"refresh_expires_in"` // 秒
}

type Manager struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	cache      *cache.Cache
}

func NewManager(secret string, accessTTL, refreshTTL time.Duration, c *cache.Cache) *Manager {
	return &Manager{
		secret:     []byte(secret),
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		cache:      c,
	}
}

// Issue 签发一对令牌，并把 refresh 的 jti 写入 Redis 白名单。
func (m *Manager) Issue(ctx context.Context, userID int64, role string) (*Pair, error) {
	if len(m.secret) == 0 {
		return nil, errors.New("jwt: empty secret")
	}
	if m.accessTTL <= 0 || m.refreshTTL <= 0 {
		return nil, errors.New("jwt: non-positive ttl")
	}
	if m.cache == nil {
		return nil, errors.New("jwt: cache not configured")
	}

	access, _, err := m.sign(userID, role, TypeAccess, m.accessTTL)
	if err != nil {
		return nil, err
	}
	refresh, refreshJTI, err := m.sign(userID, role, TypeRefresh, m.refreshTTL)
	if err != nil {
		return nil, err
	}
	if err := m.cache.Set(ctx, refreshKeyPrefix+refreshJTI, strconv.FormatInt(userID, 10), m.refreshTTL); err != nil {
		return nil, fmt.Errorf("jwt: store refresh whitelist: %w", err)
	}
	return &Pair{
		AccessToken:      access,
		RefreshToken:     refresh,
		AccessExpiresIn:  int64(m.accessTTL.Seconds()),
		RefreshExpiresIn: int64(m.refreshTTL.Seconds()),
	}, nil
}

// ParseAccess 校验 access token：签名、类型、过期、黑名单、全局撤销点。
func (m *Manager) ParseAccess(ctx context.Context, raw string) (*Claims, error) {
	claims, err := m.parse(raw, TypeAccess)
	if err != nil {
		return nil, err
	}
	if m.cache != nil {
		revoked, ok, err := m.cache.Get(ctx, blacklistPrefix+claims.ID)
		if err != nil {
			return nil, fmt.Errorf("%w: check blacklist: %v", ErrInvalidToken, err)
		}
		if ok && revoked != "" {
			return nil, ErrInvalidToken
		}
		if err := m.checkGlobalRevoke(ctx, claims); err != nil {
			return nil, err
		}
	}
	return claims, nil
}

// ConsumeRefresh 原子消费 refresh token：校验签名/类型/白名单后 GETDEL，
// 并发刷新同一个 token 时只有一个请求能成功（一次性使用 + 旋转）。
func (m *Manager) ConsumeRefresh(ctx context.Context, raw string) (*Claims, error) {
	claims, err := m.parse(raw, TypeRefresh)
	if err != nil {
		return nil, err
	}
	if m.cache == nil {
		return nil, fmt.Errorf("%w: cache not configured", ErrInvalidToken)
	}
	owner, found, err := m.cache.GetDel(ctx, refreshKeyPrefix+claims.ID)
	if err != nil {
		return nil, fmt.Errorf("%w: consume refresh: %v", ErrInvalidToken, err)
	}
	if !found || owner != strconv.FormatInt(claims.UserID, 10) {
		return nil, ErrInvalidToken
	}
	if err := m.checkGlobalRevoke(ctx, claims); err != nil {
		return nil, err
	}
	return claims, nil
}

// RevokeAccessToken 把 access token 的 jti 加入黑名单，TTL 取剩余有效期。
func (m *Manager) RevokeAccessToken(ctx context.Context, raw string) error {
	claims, err := m.parse(raw, TypeAccess)
	if err != nil {
		return nil // 非法/过期 token 无需处理
	}
	if m.cache == nil || claims.ExpiresAt == nil {
		return nil
	}
	ttl := time.Until(claims.ExpiresAt.Time)
	if ttl <= 0 {
		return nil
	}
	return m.cache.Set(ctx, blacklistPrefix+claims.ID, "1", ttl)
}

// RevokeRefreshToken 删除 refresh 白名单（幂等）。
func (m *Manager) RevokeRefreshToken(ctx context.Context, raw string) error {
	claims, err := m.parse(raw, TypeRefresh)
	if err != nil {
		return nil
	}
	if m.cache == nil {
		return nil
	}
	return m.cache.Del(ctx, refreshKeyPrefix+claims.ID)
}

// Logout 同时撤销 access（黑名单）与 refresh（删除白名单），重复调用幂等。
func (m *Manager) Logout(ctx context.Context, accessRaw, refreshRaw string) error {
	if accessRaw != "" {
		if err := m.RevokeAccessToken(ctx, accessRaw); err != nil {
			return fmt.Errorf("jwt: revoke access: %w", err)
		}
	}
	if refreshRaw != "" {
		if err := m.RevokeRefreshToken(ctx, refreshRaw); err != nil {
			return fmt.Errorf("jwt: revoke refresh: %w", err)
		}
	}
	return nil
}

// RevokeAllForUser 记录撤销时间点：签发时间早于该点的令牌全部失效（改密码/封号场景）。
func (m *Manager) RevokeAllForUser(ctx context.Context, userID int64) error {
	if m.cache == nil {
		return errors.New("jwt: cache not configured")
	}
	key := revokeAtPrefix + strconv.FormatInt(userID, 10)
	return m.cache.Set(ctx, key, strconv.FormatInt(time.Now().Unix(), 10), m.refreshTTL)
}

func (m *Manager) checkGlobalRevoke(ctx context.Context, claims *Claims) error {
	raw, ok, err := m.cache.Get(ctx, revokeAtPrefix+strconv.FormatInt(claims.UserID, 10))
	if err != nil {
		return fmt.Errorf("%w: check global revoke: %v", ErrInvalidToken, err)
	}
	if !ok || claims.IssuedAt == nil {
		return nil
	}
	revokedAt, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil
	}
	if claims.IssuedAt.Unix() < revokedAt {
		return ErrInvalidToken
	}
	return nil
}

func (m *Manager) sign(userID int64, role, tokenType string, ttl time.Duration) (string, string, error) {
	jti, err := newJTI()
	if err != nil {
		return "", "", fmt.Errorf("jwt: generate jti: %w", err)
	}
	now := time.Now()
	claims := Claims{
		UserID:    userID,
		Role:      role,
		TokenType: tokenType,
		RegisteredClaims: jwtlib.RegisteredClaims{
			ID:        jti,
			Subject:   strconv.FormatInt(userID, 10),
			Issuer:    "shop-go",
			IssuedAt:  jwtlib.NewNumericDate(now),
			ExpiresAt: jwtlib.NewNumericDate(now.Add(ttl)),
		},
	}
	signed, err := jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, claims).SignedString(m.secret)
	if err != nil {
		return "", "", fmt.Errorf("jwt sign: %w", err)
	}
	return signed, jti, nil
}

func (m *Manager) parse(raw, wantType string) (*Claims, error) {
	token, err := jwtlib.ParseWithClaims(raw, &Claims{},
		func(_ *jwtlib.Token) (any, error) {
			return m.secret, nil
		},
		jwtlib.WithValidMethods([]string{jwtlib.SigningMethodHS256.Alg()}),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid || claims.TokenType != wantType {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

func newJTI() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
