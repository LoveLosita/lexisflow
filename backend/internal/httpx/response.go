// Package httpx
// response.go 实现统一响应封装。
//
// 约定（spec D6 / D7）：
//   - 成功响应：{"data": ...} 或 {"data": ..., "pagination": {...}}
//   - 错误响应：{"error":{"code":"...","message":"..."}}
//   - HTTP 状态码由 AppError.HTTPStatus 决定，默认 200。
package httpx

import (
	"github.com/gin-gonic/gin"
)

// successBody 是成功响应的统一结构。
type successBody struct {
	Data any `json:"data"`
}

// paginatedBody 是带分页的成功响应结构。
type paginatedBody struct {
	Data       any        `json:"data"`
	Pagination Pagination `json:"pagination"`
}

// errorBody 是错误响应的统一结构。
type errorBody struct {
	Error errorEnvelope `json:"error"`
}

type errorEnvelope struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Success 返回 HTTP 200 + {"data": data}。
// data 为 nil 时 JSON 序列化为 null，调用方通常传具体对象或切片。
func Success(c *gin.Context, data any) {
	c.JSON(200, successBody{Data: data})
}

// SuccessWithPagination 返回 HTTP 200 + {"data": data, "pagination": p}。
// 用于列表接口（spec D7）。
func SuccessWithPagination(c *gin.Context, data any, p Pagination) {
	c.JSON(200, paginatedBody{Data: data, Pagination: p})
}

// Created 返回 HTTP 201 + {"data": data}。
// 用于资源创建接口（如 POST /api/admin/posts）。
func Created(c *gin.Context, data any) {
	c.JSON(201, successBody{Data: data})
}

// Error 根据 err 类型返回统一错误响应。
//
// 行为：
//   - nil 错误不输出（防御性，正常不应传入 nil）；
//   - *AppError：用其 Code/Message/HTTPStatus；
//   - 其他错误：包装为 ErrInternal（500 + INTERNAL_ERROR），不泄露原始错误细节。
//
// 内部错误（500）的原始错误仍保留在 AppError.wrap 中，调用方可通过 errors.As 取出打日志。
func Error(c *gin.Context, err error) {
	if err == nil {
		return
	}
	ae := WrapServiceError(err)
	c.JSON(ae.HTTPStatus, errorBody{
		Error: errorEnvelope{
			Code:    ae.Code,
			Message: ae.Message,
		},
	})
}
