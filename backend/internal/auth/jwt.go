// Package auth 实现 JWT 认证：token 签发、解析与 gin Bearer 中间件。
//
// 依赖方向：本包实现 service.TokenSigner 接口（定义在 service 包），
// 由 AuthService 通过 fx 注入使用；本包不依赖 service 包，避免循环依赖。
//
// 算法：HS256（HMAC-SHA256），密钥从 config.JWTConfig.Secret 注入。
package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/LoveLosita/lexisflow/internal/service"
)

// Claims 是 JWT 的自定义 claims，嵌入标准 RegisteredClaims。
//
// UserID / Username 是业务字段；RegisteredClaims 提供 exp/iat/sub 等标准字段。
type Claims struct {
	UserID   uint64 `json:"user_id"`
	Username string `json:"username"`
	jwt.RegisteredClaims
}

// Signer 负责签发与解析 JWT。
//
// 实现 service.TokenSigner 接口（Sign 方法签名与接口一致），
// 通过 fx 注入到 AuthService。
type Signer struct {
	secret []byte        // HS256 签名密钥
	ttl    time.Duration // token 有效期
}

// NewSigner 构造一个 Signer。
//
// ttl 用时长字符串（如 "24h"），由 time.ParseDuration 解析；
// secret 直接转为 []byte，HS256 要求密钥长度 >= 32 字节（安全建议，非强制）。
func NewSigner(secret, ttl string) (*Signer, error) {
	if secret == "" {
		return nil, errors.New("jwt secret must not be empty")
	}
	d, err := time.ParseDuration(ttl)
	if err != nil {
		return nil, fmt.Errorf("parse jwt ttl %q: %w", ttl, err)
	}
	if d <= 0 {
		return nil, fmt.Errorf("jwt ttl must be positive, got %v", d)
	}
	return &Signer{secret: []byte(secret), ttl: d}, nil
}

// Generate 签发 JWT。
//
// claims 包含 UserID、Username 与标准字段（sub=username、iat=now、exp=now+ttl）。
// 返回 token 字符串与过期时间。
func (s *Signer) Generate(userID uint64, username string) (string, time.Time, error) {
	now := time.Now()
	expiresAt := now.Add(s.ttl)
	claims := Claims{
		UserID:   userID,
		Username: username,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   username,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign jwt: %w", err)
	}
	return signed, expiresAt, nil
}

// Sign 实现 service.TokenSigner 接口。
//
// 与 Generate 等价，保留单独方法名是为了：
//   - 接口适配显式可见（便于 grep 找到接口实现点）；
//   - 未来若接口签名变化，只需调整 Sign 而 Generate 保持稳定。
func (s *Signer) Sign(userID uint64, username string) (string, time.Time, error) {
	return s.Generate(userID, username)
}

// Parse 解析并校验 JWT。
//
// 校验项：签名（HS256 + secret）、过期时间。
// 过期返回包装了 jwt.ErrTokenExpired 的错误（可用 errors.Is 判断）。
// 签名不匹配、格式错误等其他校验失败返回对应 jwt 错误。
func (s *Signer) Parse(tokenStr string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
		// 显式校验签名算法，防止 alg=none 攻击
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return s.secret, nil
	})
	if err != nil {
		return nil, err
	}
	return claims, nil
}

// 编译期断言：Signer 实现 service.TokenSigner 接口。
//
// 依赖方向说明：service 包不依赖 auth 包（service 只定义接口），
// auth 包依赖 service 包做断言是单向依赖，不构成循环。
// 断言能在 service.TokenSigner 签名变化时立即让 auth 编译失败，
// 比等到阶段 5 fx.Provide 时报错更早暴露问题。
var _ service.TokenSigner = (*Signer)(nil)
