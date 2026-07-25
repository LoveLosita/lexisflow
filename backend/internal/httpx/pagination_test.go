package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// newCtxWithQuery 构造一个带 query string 的 gin.Context。
func newCtxWithQuery(query string) *gin.Context {
	req := httptest.NewRequest(http.MethodGet, "/?"+query, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	return c
}

// TestParse_Default 验证缺失参数时使用默认值。
func TestParse_Default(t *testing.T) {
	c := newCtxWithQuery("")
	page, pageSize, err := Parse(c)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if page != 1 {
		t.Errorf("page = %d, want 1", page)
	}
	if pageSize != 20 {
		t.Errorf("pageSize = %d, want 20", pageSize)
	}
}

// TestParse_Explicit 验证合法的显式参数被正确解析。
func TestParse_Explicit(t *testing.T) {
	c := newCtxWithQuery("page=3&page_size=50")
	page, pageSize, err := Parse(c)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if page != 3 {
		t.Errorf("page = %d, want 3", page)
	}
	if pageSize != 50 {
		t.Errorf("pageSize = %d, want 50", pageSize)
	}
}

// TestParse_Boundaries 验证 page=1 与 page_size=1/100 边界值合法。
func TestParse_Boundaries(t *testing.T) {
	cases := []string{
		"page=1&page_size=1",
		"page=1&page_size=100",
		"page=9999&page_size=100",
	}
	for _, q := range cases {
		t.Run(q, func(t *testing.T) {
			c := newCtxWithQuery(q)
			_, _, err := Parse(c)
			if err != nil {
				t.Fatalf("unexpected err for %q: %v", q, err)
			}
		})
	}
}

// TestParse_InvalidPage 验证非整数 page 返回 INVALID_PAGINATION。
func TestParse_InvalidPage(t *testing.T) {
	c := newCtxWithQuery("page=abc")
	_, _, err := Parse(c)
	if err == nil {
		t.Fatal("expected err, got nil")
	}
	ae, ok := err.(*AppError)
	if !ok {
		t.Fatalf("err type = %T, want *AppError", err)
	}
	if ae.Code != "INVALID_PAGINATION" {
		t.Errorf("Code = %q, want INVALID_PAGINATION", ae.Code)
	}
	if ae.HTTPStatus != 400 {
		t.Errorf("HTTPStatus = %d, want 400", ae.HTTPStatus)
	}
}

// TestParse_InvalidPageSize 验证非整数 page_size 返回错误。
func TestParse_InvalidPageSize(t *testing.T) {
	c := newCtxWithQuery("page_size=xyz")
	_, _, err := Parse(c)
	if err == nil {
		t.Fatal("expected err, got nil")
	}
	if ae, ok := err.(*AppError); !ok || ae.Code != "INVALID_PAGINATION" {
		t.Fatalf("err = %v, want *AppError with INVALID_PAGINATION", err)
	}
}

// TestParse_PageTooSmall 验证 page < 1 返回错误。
func TestParse_PageTooSmall(t *testing.T) {
	c := newCtxWithQuery("page=0")
	_, _, err := Parse(c)
	if err == nil {
		t.Fatal("expected err, got nil")
	}
	if ae, ok := err.(*AppError); !ok || ae.Code != "INVALID_PAGINATION" {
		t.Fatalf("err = %v, want *AppError with INVALID_PAGINATION", err)
	}
}

// TestParse_NegativePage 验证负数 page 返回错误。
func TestParse_NegativePage(t *testing.T) {
	c := newCtxWithQuery("page=-5")
	_, _, err := Parse(c)
	if err == nil {
		t.Fatal("expected err, got nil")
	}
}

// TestParse_PageSizeTooSmall 验证 page_size < 1 返回错误。
func TestParse_PageSizeTooSmall(t *testing.T) {
	c := newCtxWithQuery("page_size=0")
	_, _, err := Parse(c)
	if err == nil {
		t.Fatal("expected err, got nil")
	}
}

// TestParse_PageSizeTooLarge 验证 page_size > 100 返回错误。
func TestParse_PageSizeTooLarge(t *testing.T) {
	c := newCtxWithQuery("page_size=101")
	_, _, err := Parse(c)
	if err == nil {
		t.Fatal("expected err, got nil")
	}
}

// TestOffset 验证 page/page_size 到 offset 的换算。
func TestOffset(t *testing.T) {
	cases := []struct {
		page, pageSize, want int
	}{
		{1, 20, 0},
		{2, 20, 20},
		{3, 50, 100},
		{1, 1, 0},
	}
	for _, tc := range cases {
		got := Offset(tc.page, tc.pageSize)
		if got != tc.want {
			t.Errorf("Offset(%d, %d) = %d, want %d", tc.page, tc.pageSize, got, tc.want)
		}
	}
}
