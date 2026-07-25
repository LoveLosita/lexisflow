package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"github.com/LoveLosita/lexisflow/internal/config"
	"github.com/LoveLosita/lexisflow/internal/model"
)

// =============================================================================
// 手写 Mock
// =============================================================================

// mockUserRepository 是 UserRepository 的内存实现，用于单元测试。
//
// 错误注入策略与 mockPostRepository 一致：err 为全局错误，xxxErr 为方法级错误。
type mockUserRepository struct {
	users            map[uint64]*model.User
	names            map[string]*model.User
	nextID           uint64
	err              error // 全局错误
	getByUsernameErr error
	countErr         error
	createErr        error
}

func newMockUserRepository() *mockUserRepository {
	return &mockUserRepository{
		users:  make(map[uint64]*model.User),
		names:  make(map[string]*model.User),
		nextID: 1,
	}
}

func (m *mockUserRepository) GetByUsername(_ context.Context, username string) (*model.User, error) {
	if m.getByUsernameErr != nil {
		return nil, m.getByUsernameErr
	}
	if m.err != nil {
		return nil, m.err
	}
	u, ok := m.names[username]
	if !ok {
		return nil, nil
	}
	return u, nil
}

func (m *mockUserRepository) Count(_ context.Context) (int64, error) {
	if m.countErr != nil {
		return 0, m.countErr
	}
	if m.err != nil {
		return 0, m.err
	}
	return int64(len(m.users)), nil
}

func (m *mockUserRepository) Create(_ context.Context, user *model.User) error {
	if m.createErr != nil {
		return m.createErr
	}
	if m.err != nil {
		return m.err
	}
	user.ID = m.nextID
	m.nextID++
	m.users[user.ID] = user
	m.names[user.Username] = user
	return nil
}

// mockTokenSigner 是 TokenSigner 的 mock 实现。
type mockTokenSigner struct {
	token     string
	expiresAt time.Time
	err       error
	called    bool
	userID    uint64
	username  string
}

func (m *mockTokenSigner) Sign(userID uint64, username string) (string, time.Time, error) {
	m.called = true
	m.userID = userID
	m.username = username
	return m.token, m.expiresAt, m.err
}

// =============================================================================
// 测试用例
// =============================================================================

func TestAuthService_LoginSuccess(t *testing.T) {
	repo := newMockUserRepository()
	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	u := &model.User{ID: 1, Username: "admin", PasswordHash: string(hash)}
	repo.users[1] = u
	repo.names["admin"] = u

	expiresAt := time.Now().Add(time.Hour)
	signer := &mockTokenSigner{token: "jwt-token", expiresAt: expiresAt}
	svc := NewAuthService(repo, signer, config.AdminConfig{}, zap.NewNop())

	token, gotExpiresAt, err := svc.Login(context.Background(), "admin", "password123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token != "jwt-token" {
		t.Errorf("expected jwt-token, got %s", token)
	}
	if !gotExpiresAt.Equal(expiresAt) {
		t.Errorf("expiresAt mismatch: got %v, want %v", gotExpiresAt, expiresAt)
	}
	if !signer.called {
		t.Error("signer.Sign should be called on successful login")
	}
	if signer.userID != 1 || signer.username != "admin" {
		t.Errorf("signer called with wrong args: userID=%d username=%q", signer.userID, signer.username)
	}
}

func TestAuthService_LoginUserNotFound(t *testing.T) {
	repo := newMockUserRepository()
	signer := &mockTokenSigner{}
	svc := NewAuthService(repo, signer, config.AdminConfig{}, zap.NewNop())

	_, _, err := svc.Login(context.Background(), "nobody", "password")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("expected ErrInvalidCredentials, got %v", err)
	}
	if signer.called {
		t.Error("signer should not be called on login failure")
	}
}

func TestAuthService_LoginWrongPassword(t *testing.T) {
	repo := newMockUserRepository()
	hash, _ := bcrypt.GenerateFromPassword([]byte("correct"), bcrypt.DefaultCost)
	u := &model.User{ID: 1, Username: "admin", PasswordHash: string(hash)}
	repo.users[1] = u
	repo.names["admin"] = u

	signer := &mockTokenSigner{}
	svc := NewAuthService(repo, signer, config.AdminConfig{}, zap.NewNop())

	_, _, err := svc.Login(context.Background(), "admin", "wrong")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("expected ErrInvalidCredentials, got %v", err)
	}
	if signer.called {
		t.Error("signer should not be called on login failure")
	}
}

func TestAuthService_InitAdmin_TableEmpty_ConfigComplete(t *testing.T) {
	repo := newMockUserRepository()
	signer := &mockTokenSigner{}
	cfg := config.AdminConfig{Username: "admin", Password: "secret123"}
	svc := NewAuthService(repo, signer, cfg, zap.NewNop())

	if err := svc.InitAdminIfNeeded(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	count, _ := repo.Count(context.Background())
	if count != 1 {
		t.Errorf("expected 1 user after init, got %d", count)
	}

	user, _ := repo.GetByUsername(context.Background(), "admin")
	if user == nil {
		t.Fatal("admin user not created")
	}
	// 验证密码哈希可校验
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("secret123")); err != nil {
		t.Errorf("password hash mismatch: %v", err)
	}
}

func TestAuthService_InitAdmin_TableEmpty_PasswordEmpty(t *testing.T) {
	repo := newMockUserRepository()
	signer := &mockTokenSigner{}
	cfg := config.AdminConfig{Username: "admin", Password: ""}
	svc := NewAuthService(repo, signer, cfg, zap.NewNop())

	if err := svc.InitAdminIfNeeded(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 密码为空时应跳过初始化，不创建用户
	count, _ := repo.Count(context.Background())
	if count != 0 {
		t.Errorf("expected 0 users when password empty, got %d", count)
	}
}

func TestAuthService_InitAdmin_TableNotEmpty(t *testing.T) {
	repo := newMockUserRepository()
	existing := &model.User{ID: 1, Username: "existing", PasswordHash: "hash"}
	repo.users[1] = existing
	repo.names["existing"] = existing
	repo.nextID = 2

	signer := &mockTokenSigner{}
	cfg := config.AdminConfig{Username: "admin", Password: "secret123"}
	svc := NewAuthService(repo, signer, cfg, zap.NewNop())

	if err := svc.InitAdminIfNeeded(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 表非空时不应创建新用户
	count, _ := repo.Count(context.Background())
	if count != 1 {
		t.Errorf("expected 1 user (not creating new), got %d", count)
	}
	if _, ok := repo.names["admin"]; ok {
		t.Error("should not create admin when table not empty")
	}
}

func TestAuthService_InitAdmin_DefaultUsername(t *testing.T) {
	repo := newMockUserRepository()
	signer := &mockTokenSigner{}
	// Username 为空，应回退为 "admin"
	cfg := config.AdminConfig{Username: "", Password: "secret123"}
	svc := NewAuthService(repo, signer, cfg, zap.NewNop())

	if err := svc.InitAdminIfNeeded(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	user, _ := repo.GetByUsername(context.Background(), "admin")
	if user == nil {
		t.Error("should create admin with default username when cfg.Username is empty")
	}
}

// =============================================================================
// 补充测试：覆盖错误路径分支（Task 17）
// =============================================================================

func TestAuthService_LoginRepoError(t *testing.T) {
	repo := newMockUserRepository()
	// GetByUsername 返回系统错误（非 nil user），Login 应原样返回该错误
	repo.getByUsernameErr = errors.New("db connection lost")
	signer := &mockTokenSigner{}
	svc := NewAuthService(repo, signer, config.AdminConfig{}, zap.NewNop())

	_, _, err := svc.Login(context.Background(), "admin", "password")
	if err == nil {
		t.Fatal("expected error when repo.GetByUsername fails, got nil")
	}
	if !errors.Is(err, repo.getByUsernameErr) {
		t.Errorf("expected wrapped getByUsernameErr, got %v", err)
	}
	if signer.called {
		t.Error("signer should not be called on repo error")
	}
}

func TestAuthService_InitAdmin_CountError(t *testing.T) {
	repo := newMockUserRepository()
	repo.countErr = errors.New("count query failed")
	signer := &mockTokenSigner{}
	cfg := config.AdminConfig{Username: "admin", Password: "secret123"}
	svc := NewAuthService(repo, signer, cfg, zap.NewNop())

	err := svc.InitAdminIfNeeded(context.Background())
	if err == nil {
		t.Fatal("expected error when repo.Count fails, got nil")
	}
	if !errors.Is(err, repo.countErr) {
		t.Errorf("expected wrapped countErr, got %v", err)
	}
	// Count 失败时不应继续创建用户
	count, _ := repo.Count(context.Background())
	if count != 0 {
		t.Errorf("should not create user when Count fails, got count=%d", count)
	}
}

func TestAuthService_InitAdmin_CreateError(t *testing.T) {
	repo := newMockUserRepository()
	repo.createErr = errors.New("insert failed")
	signer := &mockTokenSigner{}
	cfg := config.AdminConfig{Username: "admin", Password: "secret123"}
	svc := NewAuthService(repo, signer, cfg, zap.NewNop())

	err := svc.InitAdminIfNeeded(context.Background())
	if err == nil {
		t.Fatal("expected error when repo.Create fails, got nil")
	}
	if !errors.Is(err, repo.createErr) {
		t.Errorf("expected wrapped createErr, got %v", err)
	}
}
