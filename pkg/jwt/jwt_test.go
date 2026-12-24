package jwt

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ethan-y-free/shop-go/pkg/cache"
	"github.com/alicebob/miniredis/v2"
	jwtlib "github.com/golang-jwt/jwt/v5"
)

func newTestManager(t *testing.T, accessTTL, refreshTTL time.Duration) (*Manager, *miniredis.Miniredis) {
	return newTestManagerWithSecret(t, "test-secret", accessTTL, refreshTTL)
}

func newTestManagerWithSecret(t *testing.T, secret string, accessTTL, refreshTTL time.Duration) (*Manager, *miniredis.Miniredis) {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis.Run: %v", err)
	}
	t.Cleanup(mr.Close)
	c, err := cache.New(mr.Addr(), "", 0)
	if err != nil {
		t.Fatalf("cache.New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return NewManager(secret, accessTTL, refreshTTL, c), mr
}

// 正常签发 + 解析，UserID/Role/令牌类型对得上。
func TestIssueAndParse(t *testing.T) {
	m, _ := newTestManager(t, time.Hour, 2*time.Hour)
	ctx := context.Background()

	pair, err := m.Issue(ctx, 123, "admin")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	if pair.AccessToken == "" || pair.RefreshToken == "" {
		t.Fatal("Issue returned empty token")
	}
	if pair.AccessExpiresIn != 3600 || pair.RefreshExpiresIn != 7200 {
		t.Fatalf("expires = %d/%d, want 3600/7200", pair.AccessExpiresIn, pair.RefreshExpiresIn)
	}

	claims, err := m.ParseAccess(ctx, pair.AccessToken)
	if err != nil {
		t.Fatalf("ParseAccess failed: %v", err)
	}
	if claims.UserID != 123 || claims.Role != "admin" || claims.TokenType != TypeAccess {
		t.Fatalf("claims = %+v", claims)
	}
	if claims.ID == "" {
		t.Fatal("claims.ID (jti) is empty")
	}
}

func TestTokenTypesAreSeparated(t *testing.T) {
	m, _ := newTestManager(t, time.Hour, 2*time.Hour)
	ctx := context.Background()
	pair, err := m.Issue(ctx, 1, "user")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}

	if _, err := m.ParseAccess(ctx, pair.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("refresh as access err = %v, want ErrInvalidToken", err)
	}
	if _, err := m.ConsumeRefresh(ctx, pair.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("access as refresh err = %v, want ErrInvalidToken", err)
	}
}

// 过期 token：直接签一个 ExpiresAt 在过去的 token，解析应失败。
func TestParseExpiredToken(t *testing.T) {
	m, _ := newTestManager(t, time.Hour, 2*time.Hour)
	ctx := context.Background()

	claims := Claims{
		UserID:    1,
		Role:      "user",
		TokenType: TypeAccess,
		RegisteredClaims: jwtlib.RegisteredClaims{
			ID:        "expired-jti",
			IssuedAt:  jwtlib.NewNumericDate(time.Now().Add(-2 * time.Minute)),
			ExpiresAt: jwtlib.NewNumericDate(time.Now().Add(-time.Minute)),
		},
	}
	token, err := jwtlib.NewWithClaims(jwtlib.SigningMethodHS256, claims).SignedString(m.secret)
	if err != nil {
		t.Fatalf("sign expired token: %v", err)
	}

	if _, err := m.ParseAccess(ctx, token); err == nil {
		t.Fatal("ParseAccess should fail for expired token, got nil error")
	}
}

// 错误 secret 签发的 token，用正确的 Manager 解析应失败。
func TestParseWrongSecret(t *testing.T) {
	signer, _ := newTestManagerWithSecret(t, "wrong-secret", time.Hour, 2*time.Hour)
	verifier, _ := newTestManager(t, time.Hour, 2*time.Hour)
	ctx := context.Background()

	pair, err := signer.Issue(ctx, 1, "user")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	if _, err := verifier.ParseAccess(ctx, pair.AccessToken); err == nil {
		t.Fatal("ParseAccess should fail for token signed with wrong secret, got nil error")
	}
}

// 乱码 token 应失败。
func TestParseGarbage(t *testing.T) {
	m, _ := newTestManager(t, time.Hour, 2*time.Hour)
	ctx := context.Background()

	for _, raw := range []string{
		"",
		"garbage",
		"a.b.c",
		"eyJhbGciOiJIUzI1NiJ9.not-base64.signature",
	} {
		if _, err := m.ParseAccess(ctx, raw); err == nil {
			t.Errorf("ParseAccess(%q) should fail, got nil error", raw)
		}
	}
}

// 只允许 HS256：HS512 即使 secret 相同也必须拒绝。
func TestParseRejectsNonHS256(t *testing.T) {
	m, _ := newTestManager(t, time.Hour, 2*time.Hour)
	ctx := context.Background()

	claims := Claims{
		UserID:    1,
		Role:      "user",
		TokenType: TypeAccess,
		RegisteredClaims: jwtlib.RegisteredClaims{
			ID:        "hs512-jti",
			IssuedAt:  jwtlib.NewNumericDate(time.Now()),
			ExpiresAt: jwtlib.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	token, err := jwtlib.NewWithClaims(jwtlib.SigningMethodHS512, claims).SignedString(m.secret)
	if err != nil {
		t.Fatalf("sign HS512 token: %v", err)
	}

	if _, err := m.ParseAccess(ctx, token); err == nil {
		t.Fatal("ParseAccess should reject non-HS256 token, got nil error")
	}
}

func TestConsumeRefreshOneTime(t *testing.T) {
	m, _ := newTestManager(t, time.Hour, 2*time.Hour)
	ctx := context.Background()
	pair, err := m.Issue(ctx, 7, "user")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}

	claims, err := m.ConsumeRefresh(ctx, pair.RefreshToken)
	if err != nil {
		t.Fatalf("ConsumeRefresh failed: %v", err)
	}
	if claims.UserID != 7 || claims.Role != "user" {
		t.Fatalf("claims = %+v", claims)
	}
	if _, err := m.ConsumeRefresh(ctx, pair.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("second ConsumeRefresh err = %v, want ErrInvalidToken", err)
	}
}

func TestConsumeRefreshConcurrent(t *testing.T) {
	m, _ := newTestManager(t, time.Hour, 2*time.Hour)
	ctx := context.Background()
	pair, err := m.Issue(ctx, 7, "user")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}

	const n = 10
	var success atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if _, err := m.ConsumeRefresh(ctx, pair.RefreshToken); err == nil {
				success.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if got := success.Load(); got != 1 {
		t.Fatalf("concurrent refresh successes = %d, want 1", got)
	}
}

func TestLogoutRevokesBothTokens(t *testing.T) {
	m, _ := newTestManager(t, time.Hour, 2*time.Hour)
	ctx := context.Background()
	pair, err := m.Issue(ctx, 7, "user")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	if _, err := m.ParseAccess(ctx, pair.AccessToken); err != nil {
		t.Fatalf("ParseAccess before logout failed: %v", err)
	}

	if err := m.Logout(ctx, pair.AccessToken, pair.RefreshToken); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}
	if _, err := m.ParseAccess(ctx, pair.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("access after logout err = %v, want ErrInvalidToken", err)
	}
	if _, err := m.ConsumeRefresh(ctx, pair.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("refresh after logout err = %v, want ErrInvalidToken", err)
	}

	// 重复登出幂等
	if err := m.Logout(ctx, pair.AccessToken, pair.RefreshToken); err != nil {
		t.Fatalf("second Logout error = %v", err)
	}
}
