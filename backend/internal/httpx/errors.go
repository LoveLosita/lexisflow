// Package httpx 提供 HTTP 层的通用工具：统一错误模型、统一响应封装与分页参数解析。
//
// 设计要点：
//   - AppError 同时携带业务错误码（Code）、用户可读消息（Message）与 HTTP 状态码（HTTPStatus），
//     controller 层通过 httpx.Error 统一序列化为 spec D6 约定的 JSON 结构。
//   - service 层返回的哨兵错误（ErrNotFound/ErrConflict/ErrInvalidInput）通过 WrapServiceError
//     转换为 AppError，保持依赖方向单向：httpx 依赖 service，service 不感知 httpx。
package httpx

import (
	"errors"

	"github.com/LoveLosita/lexisflow/internal/service"
)

// AppError 是统一的 HTTP 业务错误类型。
//
// 同时实现 error 与可选的 Unwrap 行为：通过 wrap 字段保留底层错误，
// 便于上层 errors.Is / errors.As 透传（例如 controller 把 service 错误包成 AppError 后，
// 仍可被日志层 errors.Is(err, service.ErrNotFound) 识别）。
type AppError struct {
	Code       string // 业务错误码，如 "POST_NOT_FOUND"，对外暴露
	Message    string // 用户可读消息，对外暴露
	HTTPStatus int    // 对应 HTTP 状态码
	wrap       error  // 底层错误，可为 nil；不对外序列化
}

// Error 实现 error 接口。
func (e *AppError) Error() string {
	if e == nil {
		return ""
	}
	if e.wrap != nil {
		return e.Code + ": " + e.wrap.Error()
	}
	return e.Code + ": " + e.Message
}

// Unwrap 支持 errors.Is / errors.As 透传到底层错误。
func (e *AppError) Unwrap() error {
	return e.wrap
}

// WithWrap 返回一个携带底层错误的 AppError 副本，便于保留错误链。
// 不修改原对象，避免共享状态。
func (e *AppError) WithWrap(err error) *AppError {
	ne := *e
	ne.wrap = err
	return &ne
}

// NewBadRequest 构造 400 错误。
func NewBadRequest(code, msg string) *AppError {
	return &AppError{Code: code, Message: msg, HTTPStatus: 400}
}

// NewUnauthorized 构造 401 错误。
func NewUnauthorized(code, msg string) *AppError {
	return &AppError{Code: code, Message: msg, HTTPStatus: 401}
}

// NewNotFound 构造 404 错误。
func NewNotFound(code, msg string) *AppError {
	return &AppError{Code: code, Message: msg, HTTPStatus: 404}
}

// NewConflict 构造 409 错误。
func NewConflict(code, msg string) *AppError {
	return &AppError{Code: code, Message: msg, HTTPStatus: 409}
}

// NewInternal 构造 500 错误，code 固定 "INTERNAL_ERROR"。
// 内部错误不对外暴露细节，msg 仅用于日志与默认响应消息。
func NewInternal(msg string) *AppError {
	return &AppError{Code: "INTERNAL_ERROR", Message: msg, HTTPStatus: 500}
}

// NewRequestEntityTooLarge 构造 413 错误。
// 用于媒体上传文件过大（spec 第 19 接口：413 + FILE_TOO_LARGE）。
func NewRequestEntityTooLarge(code, msg string) *AppError {
	return &AppError{Code: code, Message: msg, HTTPStatus: 413}
}

// 预定义错误变量。controller / middleware 直接复用，避免重复构造。
var (
	ErrUnauthorized       = NewUnauthorized("UNAUTHORIZED", "authentication required")
	ErrTokenExpired       = NewUnauthorized("TOKEN_EXPIRED", "token expired")
	ErrTokenInvalid       = NewUnauthorized("TOKEN_INVALID", "token invalid")
	ErrInvalidCredentials = NewUnauthorized("INVALID_CREDENTIALS", "invalid username or password")
	ErrInvalidRequest     = NewBadRequest("INVALID_REQUEST", "invalid request")
	ErrInternal           = NewInternal("internal error")
	// ErrFileTooLarge 媒体上传文件超过大小限制（spec 第 19 接口）。
	ErrFileTooLarge = NewRequestEntityTooLarge("FILE_TOO_LARGE", "file too large")
	// ErrInvalidFileType 媒体上传文件类型不在白名单（spec 第 19 接口）。
	ErrInvalidFileType = NewBadRequest("INVALID_FILE_TYPE", "invalid file type")
)

// WrapServiceError 把 service 层返回的错误转换为 AppError。
//
// 映射规则：
//   - errors.Is(err, service.ErrNotFound)  → 404 + NOT_FOUND
//   - errors.Is(err, service.ErrConflict)  → 409 + CONFLICT
//   - errors.Is(err, service.ErrInvalidInput) → 400 + INVALID_INPUT
//   - errors.Is(err, service.ErrFileTooLarge) → 413 + FILE_TOO_LARGE
//   - errors.Is(err, service.ErrInvalidFileType) → 400 + INVALID_FILE_TYPE
//   - 其他 → ErrInternal（500 + INTERNAL_ERROR）
//
// 已是 *AppError 的错误原样返回（避免双重包装）。
// nil 输入返回 nil（调用方需自行判断）。
func WrapServiceError(err error) *AppError {
	if err == nil {
		return nil
	}
	var ae *AppError
	if errors.As(err, &ae) {
		return ae
	}
	switch {
	case errors.Is(err, service.ErrNotFound):
		return NewNotFound("NOT_FOUND", err.Error()).WithWrap(err)
	case errors.Is(err, service.ErrConflict):
		return NewConflict("CONFLICT", err.Error()).WithWrap(err)
	case errors.Is(err, service.ErrInvalidInput):
		return NewBadRequest("INVALID_INPUT", err.Error()).WithWrap(err)
	case errors.Is(err, service.ErrFileTooLarge):
		return ErrFileTooLarge.WithWrap(err)
	case errors.Is(err, service.ErrInvalidFileType):
		return ErrInvalidFileType.WithWrap(err)
	default:
		return ErrInternal.WithWrap(err)
	}
}
