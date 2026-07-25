package service

import "errors"

// 业务错误哨兵值。service 层返回 fmt.Errorf("%w: ...", ErrXxx) 包装的错误，
// 调用方（controller / httpx）通过 errors.Is 识别并映射为 HTTP 状态码与业务错误码。
//
// 阶段 4 的 httpx.errors 会把这些 sentinel 错误转换为 AppError。
var (
	// ErrNotFound 表示请求的资源不存在。
	ErrNotFound = errors.New("not found")
	// ErrConflict 表示资源冲突（如 slug 重复）。
	ErrConflict = errors.New("conflict")
	// ErrInvalidInput 表示输入参数无效。
	ErrInvalidInput = errors.New("invalid input")
)
