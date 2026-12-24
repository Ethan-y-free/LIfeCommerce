package user

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Ethan-y-free/shop-go/pkg/cache"
	"github.com/Ethan-y-free/shop-go/pkg/jwt"
	"github.com/alicebob/miniredis/v2"
	"golang.org/x/crypto/bcrypt"
)

// ---------- fake Repository ----------
type fakeRepo struct {
	users     map[string]*User
	nextID    int64
	createErr error
	getErr    error
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{users: make(map[string]*User), nextID: 1}
}

func (f *fakeRepo) Create(ctx context.Context, u *User) error {
	if f.createErr != nil {
		return f.createErr
	}
	if _, ok := f.users[u.Email]; ok {
		return ErrEmailExists
	}
	u.ID = f.nextID
	f.nextID++
	f.users[u.Email] = u
	return nil
}

func (f *fakeRepo) GetByEmail(ctx context.Context, email string) (*User, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	u, ok := f.users[email]
	if !ok {
		return nil, ErrNotFound
	}
	return u, nil
}

func (f *fakeRepo) GetByID(ctx context.Context, id int64) (*User, error) {
	for _, u := range f.users {
		if u.ID == id {
			return u, nil
		}
	}
	return nil, ErrNotFound
}

// ---------- 测试辅助 ----------

const testSecret = "test-secret"

func newTestService(t *testing.T, repo Repository) *Service {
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
	return NewService(repo, jwt.NewManager(testSecret, time.Hour, 24*time.Hour, c), 4)
}

func validRegisterReq() *RegisterReq {
	return &RegisterReq{
		Email:    "alice@example.com",
		Password: "password123",
		Nickname: "Alice",
	}
}

// ---------- 注册 ----------

func TestRegister_Success(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(t, repo)
	ctx := context.Background()

	resp, err := svc.Register(ctx, validRegisterReq())
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if resp.AccessToken == "" {
		t.Fatal("expected non-empty access token")
	}
	if resp.RefreshToken == "" {
		t.Fatal("expected non-empty refresh token")
	}
	if resp.ExpiresIn <= 0 || resp.RefreshExpiresIn <= 0 {
		t.Fatalf("expires = %d/%d, want > 0", resp.ExpiresIn, resp.RefreshExpiresIn)
	}
	if resp.User.Email != "alice@example.com" {
		t.Errorf("User.Email = %q", resp.User.Email)
	}

	// 密码必须是 bcrypt hash，且能校验通过
	stored := repo.users["alice@example.com"]
	if stored == nil {
		t.Fatal("user not stored")
	}
	if stored.PasswordHash == "password123" {
		t.Fatal("password stored in plaintext")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(stored.PasswordHash), []byte("password123")); err != nil {
		t.Fatalf("stored hash does not match password: %v", err)
	}

	// token 能被同一个 Manager 解析
	claims, err := svc.tokens.ParseAccess(ctx, resp.AccessToken)
	if err != nil {
		t.Fatalf("ParseAccess failed: %v", err)
	}
	if claims.UserID != stored.ID {
		t.Errorf("claims.UserID = %d, want %d", claims.UserID, stored.ID)
	}
}

func TestRegister_DuplicateEmail(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(t, repo)
	ctx := context.Background()

	if _, err := svc.Register(ctx, validRegisterReq()); err != nil {
		t.Fatalf("first Register failed: %v", err)
	}

	_, err := svc.Register(ctx, validRegisterReq())
	if !errors.Is(err, ErrEmailExists) {
		t.Fatalf("err = %v, want ErrEmailExists", err)
	}
}

func TestRegister_InvalidEmail(t *testing.T) {
	svc := newTestService(t, newFakeRepo())
	req := validRegisterReq()
	req.Email = "not-an-email"

	_, err := svc.Register(context.Background(), req)
	if !errors.Is(err, ErrInvalidParam) {
		t.Fatalf("err = %v, want ErrInvalidParam", err)
	}
}

func TestRegister_NormalizesEmail(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(t, repo)
	ctx := context.Background()

	req := validRegisterReq()
	req.Email = " Alice <ALICE@Example.COM> "

	resp, err := svc.Register(ctx, req)
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}

	// 存储层只应有规范化后的地址
	stored := repo.users["alice@example.com"]
	if stored == nil {
		t.Fatalf("expected user stored under %q, got keys: %v", "alice@example.com", keys(repo.users))
	}
	if stored.Email != "alice@example.com" {
		t.Errorf("stored.Email = %q, want %q", stored.Email, "alice@example.com")
	}

	// 响应里的 email 也应是规范化后的
	if resp.User.Email != "alice@example.com" {
		t.Errorf("resp.User.Email = %q, want %q", resp.User.Email, "alice@example.com")
	}

	// 用纯地址能登录，证明注册和登录用同一套规范化
	if _, err := svc.Login(ctx, &LoginReq{
		Email:    "alice@example.com",
		Password: "password123",
	}); err != nil {
		t.Fatalf("Login with normalized email failed: %v", err)
	}

	// 用带显示名的原始串登录也应成功（Login 同样规范化）
	if _, err := svc.Login(ctx, &LoginReq{
		Email:    " Alice <ALICE@Example.COM> ",
		Password: "password123",
	}); err != nil {
		t.Fatalf("Login with display-name email failed: %v", err)
	}
}

// keys 辅助：测试失败时打印 map 的 key，方便定位
func keys(m map[string]*User) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestRegister_PasswordTooShort(t *testing.T) {
	svc := newTestService(t, newFakeRepo())
	req := validRegisterReq()
	req.Password = "short"

	_, err := svc.Register(context.Background(), req)
	if !errors.Is(err, ErrInvalidParam) {
		t.Fatalf("err = %v, want ErrInvalidParam", err)
	}
}

func TestRegister_PasswordTooLong(t *testing.T) {
	svc := newTestService(t, newFakeRepo())
	req := validRegisterReq()
	req.Password = strings.Repeat("a", 65) // 65 字节 > 64

	_, err := svc.Register(context.Background(), req)
	if !errors.Is(err, ErrInvalidParam) {
		t.Fatalf("err = %v, want ErrInvalidParam", err)
	}
}

func TestRegister_NicknameTooLong(t *testing.T) {
	svc := newTestService(t, newFakeRepo())
	req := validRegisterReq()
	req.Nickname = strings.Repeat("张", 65) // 65 个字符 > 64

	_, err := svc.Register(context.Background(), req)
	if !errors.Is(err, ErrInvalidParam) {
		t.Fatalf("err = %v, want ErrInvalidParam", err)
	}
}

// ---------- 登录 ----------

func TestLogin_Success(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(t, repo)
	ctx := context.Background()

	if _, err := svc.Register(ctx, validRegisterReq()); err != nil {
		t.Fatalf("Register failed: %v", err)
	}

	resp, err := svc.Login(ctx, &LoginReq{
		Email:    "alice@example.com",
		Password: "password123",
	})
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	if resp.AccessToken == "" {
		t.Fatal("expected non-empty access token")
	}
}

func TestLogin_UserNotFound(t *testing.T) {
	svc := newTestService(t, newFakeRepo())

	_, err := svc.Login(context.Background(), &LoginReq{
		Email:    "nobody@example.com",
		Password: "password123",
	})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(t, repo)
	ctx := context.Background()

	if _, err := svc.Register(ctx, validRegisterReq()); err != nil {
		t.Fatalf("Register failed: %v", err)
	}

	_, err := svc.Login(ctx, &LoginReq{
		Email:    "alice@example.com",
		Password: "wrong-password",
	})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
}

func TestLogin_Inactive(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(t, repo)
	ctx := context.Background()

	if _, err := svc.Register(ctx, validRegisterReq()); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	// 手动禁用
	repo.users["alice@example.com"].Status = StatusDisabled

	_, err := svc.Login(ctx, &LoginReq{
		Email:    "alice@example.com",
		Password: "password123",
	})
	if !errors.Is(err, ErrInactive) {
		t.Fatalf("err = %v, want ErrInactive", err)
	}
}

// ---------- Me ----------

func TestMe_Success(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(t, repo)
	ctx := context.Background()

	resp, err := svc.Register(ctx, validRegisterReq())
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}

	me, err := svc.Me(ctx, resp.User.ID)
	if err != nil {
		t.Fatalf("Me failed: %v", err)
	}
	if me.Email != "alice@example.com" {
		t.Errorf("Email = %q", me.Email)
	}
}

func TestMe_NotFound(t *testing.T) {
	svc := newTestService(t, newFakeRepo())

	_, err := svc.Me(context.Background(), 999)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

// ---------- Refresh / Logout ----------

func TestRefresh_SuccessAndOneTime(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(t, repo)
	ctx := context.Background()

	reg, err := svc.Register(ctx, validRegisterReq())
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}

	refreshed, err := svc.Refresh(ctx, reg.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}
	if refreshed.AccessToken == "" || refreshed.RefreshToken == "" {
		t.Fatal("Refresh returned empty token")
	}
	if refreshed.RefreshToken == reg.RefreshToken {
		t.Fatal("refresh token should be rotated")
	}
	if refreshed.User.ID != reg.User.ID {
		t.Fatalf("user id = %d, want %d", refreshed.User.ID, reg.User.ID)
	}
	claims, err := svc.tokens.ParseAccess(ctx, refreshed.AccessToken)
	if err != nil || claims.UserID != reg.User.ID {
		t.Fatalf("ParseAccess(new access) = (%+v, %v)", claims, err)
	}

	// 旧 refresh token 已被消费，不能再次使用
	if _, err := svc.Refresh(ctx, reg.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("reuse old refresh err = %v, want ErrInvalidToken", err)
	}
}

func TestRefresh_InvalidToken(t *testing.T) {
	svc := newTestService(t, newFakeRepo())
	ctx := context.Background()

	for _, raw := range []string{"", "   ", "garbage"} {
		if _, err := svc.Refresh(ctx, raw); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("Refresh(%q) err = %v, want ErrInvalidToken", raw, err)
		}
	}
}

func TestRefresh_InactiveUser(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(t, repo)
	ctx := context.Background()

	reg, err := svc.Register(ctx, validRegisterReq())
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	repo.users["alice@example.com"].Status = StatusDisabled

	if _, err := svc.Refresh(ctx, reg.RefreshToken); !errors.Is(err, ErrInactive) {
		t.Fatalf("err = %v, want ErrInactive", err)
	}
}

func TestLogout_RevokesTokens(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(t, repo)
	ctx := context.Background()

	reg, err := svc.Register(ctx, validRegisterReq())
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if err := svc.Logout(ctx, reg.AccessToken, reg.RefreshToken); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}
	if _, err := svc.tokens.ParseAccess(ctx, reg.AccessToken); err == nil {
		t.Fatal("access token should be revoked after logout")
	}
	if _, err := svc.Refresh(ctx, reg.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("refresh after logout err = %v, want ErrInvalidToken", err)
	}
}
