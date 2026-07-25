package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"

	"github.com/LoveLosita/lexisflow/internal/config"
	"github.com/LoveLosita/lexisflow/internal/model"
	"github.com/LoveLosita/lexisflow/internal/repository"
)

// ErrInvalidCredentials 表示登录凭据无效（用户名不存在或密码错误）。
//
// 故意不区分"用户不存在"与"密码错误"，避免用户名枚举攻击。
var ErrInvalidCredentials = errors.New("invalid credentials")

// TokenSigner 定义 JWT 签发接口。
//
// 定义在 service 包而非 auth 包，是为了让 AuthService 依赖此抽象而非 auth 包的具体实现，
// 保证依赖方向正确（service 不依赖 auth；阶段 4 的 auth 包实现此接口并通过 fx 注入）。
type TokenSigner interface {
	Sign(userID uint64, username string) (token string, expiresAt time.Time, err error)
}

// AuthService 定义认证业务逻辑接口。
type AuthService interface {
	Login(ctx context.Context, username, password string) (token string, expiresAt time.Time, err error)
	InitAdminIfNeeded(ctx context.Context) error
}

type authService struct {
	userRepo repository.UserRepository
	signer   TokenSigner
	adminCfg config.AdminConfig
	logger   *zap.Logger
}

// NewAuthService 构造一个 AuthService 实现。
//
// 依赖 logger 用于在 InitAdminIfNeeded 中记录 warn/info 日志（如密码为空跳过初始化）。
func NewAuthService(userRepo repository.UserRepository, signer TokenSigner, adminCfg config.AdminConfig, logger *zap.Logger) AuthService {
	return &authService{
		userRepo: userRepo,
		signer:   signer,
		adminCfg: adminCfg,
		logger:   logger,
	}
}

// Login 校验用户名密码并签发 JWT。
//
// 安全要点：
//   - 用户不存在与密码错误都返回 ErrInvalidCredentials，不区分以避免用户名枚举；
//   - 密码用 bcrypt.CompareHashAndPassword 校验，常量时间比较避免时序攻击。
func (s *authService) Login(ctx context.Context, username, password string) (string, time.Time, error) {
	user, err := s.userRepo.GetByUsername(ctx, username)
	if err != nil {
		return "", time.Time{}, err
	}
	if user == nil {
		return "", time.Time{}, ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return "", time.Time{}, ErrInvalidCredentials
	}

	return s.signer.Sign(user.ID, user.Username)
}

// InitAdminIfNeeded 在 users 表为空时初始化管理员账户。
//
// 行为：
//   - users 表非空：跳过（不覆盖已有配置）
//   - adminCfg.Password 为空：记录 warn 日志并跳过（避免创建空密码管理员）
//   - users 表为空且配置完整：用 bcrypt（cost=10）哈希密码后创建管理员
func (s *authService) InitAdminIfNeeded(ctx context.Context) error {
	count, err := s.userRepo.Count(ctx)
	if err != nil {
		return fmt.Errorf("count users: %w", err)
	}
	if count > 0 {
		return nil
	}

	if s.adminCfg.Password == "" {
		s.logger.Warn("skip admin init: admin.password is empty, set it via LEXISFLOW_ADMIN_PASSWORD env")
		return nil
	}

	username := s.adminCfg.Username
	if username == "" {
		username = "admin"
	}

	// bcrypt.DefaultCost = 10，与 spec D2 一致
	hash, err := bcrypt.GenerateFromPassword([]byte(s.adminCfg.Password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash admin password: %w", err)
	}

	now := time.Now()
	user := &model.User{
		Username:     username,
		PasswordHash: string(hash),
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.userRepo.Create(ctx, user); err != nil {
		return fmt.Errorf("create admin: %w", err)
	}

	s.logger.Info("admin user initialized", zap.String("username", username))
	return nil
}
