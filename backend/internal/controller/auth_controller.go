// Package controller
// auth_controller.go 实现登录相关的 HTTP handler。
package controller

import (
	"errors"

	"github.com/gin-gonic/gin"

	"github.com/LoveLosita/lexisflow/internal/httpx"
	"github.com/LoveLosita/lexisflow/internal/service"
)

// AuthController 处理认证相关的 HTTP 请求。
type AuthController struct {
	svc service.AuthService
}

// NewAuthController 构造一个 AuthController。
func NewAuthController(svc service.AuthService) *AuthController {
	return &AuthController{svc: svc}
}

// loginRequest 是登录请求体。
type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// loginResponse 是登录成功响应体的 data 部分。
type loginResponse struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
}

// Login 处理 POST /api/auth/login。
//
// 校验用户名密码，成功返回 JWT token + 过期时间（RFC3339 格式）。
// 失败返回 401 + INVALID_CREDENTIALS（不区分用户不存在与密码错误）。
func (ac *AuthController) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.NewBadRequest("INVALID_REQUEST", err.Error()))
		return
	}

	token, expiresAt, err := ac.svc.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		httpx.Error(c, mapLoginError(err))
		return
	}

	httpx.Success(c, loginResponse{
		Token:     token,
		ExpiresAt: expiresAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	})
}

// mapLoginError 把登录错误映射为 AppError。
//
// service.AuthService.Login 返回的错误有两种：
//   - service.ErrInvalidCredentials（用户不存在或密码错误）→ 401 + INVALID_CREDENTIALS
//   - 其他（如 DB 错误）→ 500 + INTERNAL_ERROR
//
// service.ErrInvalidCredentials 是独立哨兵值（不在 errors.go 的三个通用错误中），
// httpx.WrapServiceError 无法识别，需在此显式映射。
func mapLoginError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, service.ErrInvalidCredentials) {
		return httpx.ErrInvalidCredentials.WithWrap(err)
	}
	return httpx.ErrInternal.WithWrap(err)
}
