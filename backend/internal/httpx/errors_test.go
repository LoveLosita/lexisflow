package httpx

import (
	"errors"
	"fmt"
	"testing"

	"github.com/LoveLosita/lexisflow/internal/service"
)

// TestAppError_Error 验证 Error() 字符串包含 Code。
func TestAppError_Error(t *testing.T) {
	e := NewBadRequest("BAD_REQUEST", "bad input")
	if got := e.Error(); got != "BAD_REQUEST: bad input" {
		t.Fatalf("Error() = %q, want %q", got, "BAD_REQUEST: bad input")
	}
}

// TestAppError_Error_Nil 验证 nil AppError 的 Error() 不 panic。
func TestAppError_Error_Nil(t *testing.T) {
	var e *AppError
	if got := e.Error(); got != "" {
		t.Fatalf("Error() = %q, want empty", got)
	}
}

// TestAppError_WithWrap 验证 WithWrap 保留底层错误链且不修改原对象。
func TestAppError_WithWrap(t *testing.T) {
	original := NewNotFound("NOT_FOUND", "not found")
	underlying := errors.New("db error")
	wrapped := original.WithWrap(underlying)

	// 原对象不受影响
	if original.wrap != nil {
		t.Fatalf("original.wrap should be nil, got %v", original.wrap)
	}
	// 副本保留底层错误
	if !errors.Is(wrapped, underlying) {
		t.Fatalf("errors.Is(wrapped, underlying) = false, want true")
	}
	// Code/HTTPStatus 不变
	if wrapped.Code != original.Code || wrapped.HTTPStatus != original.HTTPStatus {
		t.Fatalf("wrapped fields changed: code=%s status=%d", wrapped.Code, wrapped.HTTPStatus)
	}
}

// TestConstructors 验证各构造函数返回正确的 HTTPStatus 与 Code。
func TestConstructors(t *testing.T) {
	cases := []struct {
		name   string
		got    *AppError
		code   string
		status int
	}{
		{"BadRequest", NewBadRequest("BAD", "x"), "BAD", 400},
		{"Unauthorized", NewUnauthorized("UNAUTH", "x"), "UNAUTH", 401},
		{"NotFound", NewNotFound("NF", "x"), "NF", 404},
		{"Conflict", NewConflict("CONF", "x"), "CONF", 409},
		{"Internal", NewInternal("boom"), "INTERNAL_ERROR", 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got.Code != tc.code {
				t.Errorf("Code = %q, want %q", tc.got.Code, tc.code)
			}
			if tc.got.HTTPStatus != tc.status {
				t.Errorf("HTTPStatus = %d, want %d", tc.got.HTTPStatus, tc.status)
			}
		})
	}
}

// TestPredefinedErrors 验证预定义错误变量的字段值符合 spec D6。
func TestPredefinedErrors(t *testing.T) {
	cases := []struct {
		name   string
		err    *AppError
		code   string
		status int
	}{
		{"ErrUnauthorized", ErrUnauthorized, "UNAUTHORIZED", 401},
		{"ErrTokenExpired", ErrTokenExpired, "TOKEN_EXPIRED", 401},
		{"ErrTokenInvalid", ErrTokenInvalid, "TOKEN_INVALID", 401},
		{"ErrInvalidCredentials", ErrInvalidCredentials, "INVALID_CREDENTIALS", 401},
		{"ErrInvalidRequest", ErrInvalidRequest, "INVALID_REQUEST", 400},
		{"ErrInternal", ErrInternal, "INTERNAL_ERROR", 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.err.Code != tc.code {
				t.Errorf("Code = %q, want %q", tc.err.Code, tc.code)
			}
			if tc.err.HTTPStatus != tc.status {
				t.Errorf("HTTPStatus = %d, want %d", tc.err.HTTPStatus, tc.status)
			}
		})
	}
}

// TestWrapServiceError 验证 service 哨兵错误到 AppError 的映射。
func TestWrapServiceError(t *testing.T) {
	t.Run("nil returns nil", func(t *testing.T) {
		if got := WrapServiceError(nil); got != nil {
			t.Fatalf("got = %v, want nil", got)
		}
	})

	t.Run("ErrNotFound -> 404 NOT_FOUND", func(t *testing.T) {
		err := fmt.Errorf("%w: post not found", service.ErrNotFound)
		ae := WrapServiceError(err)
		if ae.HTTPStatus != 404 {
			t.Errorf("HTTPStatus = %d, want 404", ae.HTTPStatus)
		}
		if ae.Code != "NOT_FOUND" {
			t.Errorf("Code = %q, want NOT_FOUND", ae.Code)
		}
		// 底层错误链可透传
		if !errors.Is(ae, service.ErrNotFound) {
			t.Errorf("errors.Is(ae, service.ErrNotFound) = false, want true")
		}
	})

	t.Run("ErrConflict -> 409 CONFLICT", func(t *testing.T) {
		err := fmt.Errorf("%w: slug conflict", service.ErrConflict)
		ae := WrapServiceError(err)
		if ae.HTTPStatus != 409 {
			t.Errorf("HTTPStatus = %d, want 409", ae.HTTPStatus)
		}
		if ae.Code != "CONFLICT" {
			t.Errorf("Code = %q, want CONFLICT", ae.Code)
		}
	})

	t.Run("ErrInvalidInput -> 400 INVALID_INPUT", func(t *testing.T) {
		err := fmt.Errorf("%w: title required", service.ErrInvalidInput)
		ae := WrapServiceError(err)
		if ae.HTTPStatus != 400 {
			t.Errorf("HTTPStatus = %d, want 400", ae.HTTPStatus)
		}
		if ae.Code != "INVALID_INPUT" {
			t.Errorf("Code = %q, want INVALID_INPUT", ae.Code)
		}
	})

	t.Run("unknown error -> 500 INTERNAL_ERROR", func(t *testing.T) {
		err := errors.New("some db connection error")
		ae := WrapServiceError(err)
		if ae.HTTPStatus != 500 {
			t.Errorf("HTTPStatus = %d, want 500", ae.HTTPStatus)
		}
		if ae.Code != "INTERNAL_ERROR" {
			t.Errorf("Code = %q, want INTERNAL_ERROR", ae.Code)
		}
		// 原始错误可透传
		if !errors.Is(ae, err) {
			t.Errorf("errors.Is(ae, original) = false, want true")
		}
	})

	t.Run("already AppError returns itself", func(t *testing.T) {
		original := NewNotFound("POST_NOT_FOUND", "post not found")
		got := WrapServiceError(original)
		if got != original {
			t.Fatalf("got = %p, want %p (same instance)", got, original)
		}
	})

	t.Run("wrapped AppError via errors.As returns inner", func(t *testing.T) {
		original := NewBadRequest("CUSTOM", "x")
		wrapped := fmt.Errorf("outer: %w", original)
		got := WrapServiceError(wrapped)
		if got.Code != "CUSTOM" || got.HTTPStatus != 400 {
			t.Fatalf("got = %+v, want inner AppError", got)
		}
	})
}
