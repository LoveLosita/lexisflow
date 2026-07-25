// Package auth
// middleware.go 实现 gin Bearer 认证中间件。
//
// 流程：
//  1. 从 Authorization 头取 "Bearer <token>"；
//  2. 缺失头 → 401 + UNAUTHORIZED；
//  3. 格式错误 → 401 + TOKEN_INVALID；
//  4. 调用 Signer.Parse：过期 → 401 + TOKEN_EXPIRED；其他错误 → 401 + TOKEN_INVALID；
//  5. 成功 → claims 写入 gin.Context，c.Next()。
package auth

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"github.com/LoveLosita/lexisflow/internal/httpx"
)

// claimsKey 是 gin.Context 中 claims 的存储 key。
const claimsKey = "auth.claims"

// RequireAuth 返回一个 gin 中间件，校验 Bearer token 并把 Claims 注入 context。
//
// 校验失败统一通过 httpx.Error 返回 401 + 对应业务错误码（spec D6）。
// 校验成功后，下游 handler 可通过 GetClaims(c) 取出 *Claims。
func RequireAuth(signer *Signer) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.GetHeader("Authorization")
		if raw == "" {
			httpx.Error(c, httpx.ErrUnauthorized)
			c.Abort()
			return
		}

		// 期望格式："Bearer <token>"，Bearer 后跟一个空格
		const prefix = "Bearer "
		if !strings.HasPrefix(raw, prefix) {
			httpx.Error(c, httpx.ErrTokenInvalid)
			c.Abort()
			return
		}
		tokenStr := strings.TrimPrefix(raw, prefix)
		if tokenStr == "" {
			httpx.Error(c, httpx.ErrTokenInvalid)
			c.Abort()
			return
		}

		claims, err := signer.Parse(tokenStr)
		if err != nil {
			// 区分过期与其他无效：过期单独返回 TOKEN_EXPIRED
			if errors.Is(err, jwt.ErrTokenExpired) {
				httpx.Error(c, httpx.ErrTokenExpired)
			} else {
				httpx.Error(c, httpx.ErrTokenInvalid)
			}
			c.Abort()
			return
		}

		c.Set(claimsKey, claims)
		c.Next()
	}
}

// GetClaims 从 gin.Context 取出 RequireAuth 注入的 *Claims。
//
// 第二个返回值表示是否存在（未经过中间件或校验失败时为 false）。
// 调用方应在 admin handler 中使用，且信任中间件已校验通过。
func GetClaims(c *gin.Context) (*Claims, bool) {
	v, exists := c.Get(claimsKey)
	if !exists {
		return nil, false
	}
	claims, ok := v.(*Claims)
	return claims, ok
}
