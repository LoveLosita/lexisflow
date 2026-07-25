package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// errorResp 是错误响应的解析结构。
type errorResp struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// setupEngine 构造一个带 RequireAuth 中间件的 gin engine，路径 /protected 由 okHandler 处理。
func setupEngine(t *testing.T, signer *Signer) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/protected", RequireAuth(signer), func(c *gin.Context) {
		claims, ok := GetClaims(c)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "no claims"})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"user_id":  claims.UserID,
			"username": claims.Username,
		})
	})
	return r
}

// doRequest 发起一个带指定 Authorization 头的 GET 请求。
func doRequest(r *gin.Engine, authHeader string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// parseError 解析错误响应体。
func parseError(t *testing.T, w *httptest.ResponseRecorder) errorResp {
	t.Helper()
	var er errorResp
	if err := json.Unmarshal(w.Body.Bytes(), &er); err != nil {
		t.Fatalf("unmarshal error body %q: %v", w.Body.String(), err)
	}
	return er
}

// TestRequireAuth_NoHeader 验证缺失 Authorization 头返回 401 + UNAUTHORIZED。
func TestRequireAuth_NoHeader(t *testing.T) {
	signer := testSigner(t, "k", "1h")
	r := setupEngine(t, signer)

	w := doRequest(r, "")
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", w.Code)
	}
	er := parseError(t, w)
	if er.Error.Code != "UNAUTHORIZED" {
		t.Errorf("code = %q, want UNAUTHORIZED", er.Error.Code)
	}
}

// TestRequireAuth_WrongScheme 验证非 Bearer 前缀返回 401 + TOKEN_INVALID。
func TestRequireAuth_WrongScheme(t *testing.T) {
	signer := testSigner(t, "k", "1h")
	r := setupEngine(t, signer)

	cases := []string{
		"Token abc.def.ghi",
		"Bearer",             // 缺空格与 token
		"Bearer ",            // 空 token
		"bearer abc.def.ghi", // 小写 bearer（区分大小写）
	}
	for _, h := range cases {
		t.Run(h, func(t *testing.T) {
			w := doRequest(r, h)
			if w.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401", w.Code)
			}
			er := parseError(t, w)
			if er.Error.Code != "TOKEN_INVALID" {
				t.Errorf("code = %q, want TOKEN_INVALID", er.Error.Code)
			}
		})
	}
}

// TestRequireAuth_ValidToken 验证有效 token 通过且 claims 注入 context。
func TestRequireAuth_ValidToken(t *testing.T) {
	signer := testSigner(t, "k", "1h")
	r := setupEngine(t, signer)

	token, _, err := signer.Generate(42, "alice")
	if err != nil {
		t.Fatalf("Generate err = %v", err)
	}

	w := doRequest(r, "Bearer "+token)
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}

	var body struct {
		UserID   uint64 `json:"user_id"`
		Username string `json:"username"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if body.UserID != 42 {
		t.Errorf("user_id = %d, want 42", body.UserID)
	}
	if body.Username != "alice" {
		t.Errorf("username = %q, want alice", body.Username)
	}
}

// TestRequireAuth_ExpiredToken 验证过期 token 返回 401 + TOKEN_EXPIRED。
func TestRequireAuth_ExpiredToken(t *testing.T) {
	signer := testSigner(t, "k", "1ms")
	r := setupEngine(t, signer)

	token, _, err := signer.Generate(1, "u")
	if err != nil {
		t.Fatalf("Generate err = %v", err)
	}
	time.Sleep(10 * time.Millisecond)

	w := doRequest(r, "Bearer "+token)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", w.Code)
	}
	er := parseError(t, w)
	if er.Error.Code != "TOKEN_EXPIRED" {
		t.Errorf("code = %q, want TOKEN_EXPIRED", er.Error.Code)
	}
}

// TestRequireAuth_InvalidToken 验证篡改 token 返回 401 + TOKEN_INVALID。
func TestRequireAuth_InvalidToken(t *testing.T) {
	signer := testSigner(t, "k", "1h")
	r := setupEngine(t, signer)

	token, _, err := signer.Generate(1, "u")
	if err != nil {
		t.Fatalf("Generate err = %v", err)
	}
	// 篡改签名段末尾
	tampered := token[:len(token)-1] + "X"

	w := doRequest(r, "Bearer "+tampered)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", w.Code)
	}
	er := parseError(t, w)
	if er.Error.Code != "TOKEN_INVALID" {
		t.Errorf("code = %q, want TOKEN_INVALID", er.Error.Code)
	}
}

// TestGetClaims_NoMiddleware 验证未经过中间件时 GetClaims 返回 false。
func TestGetClaims_NoMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if _, ok := GetClaims(c); ok {
		t.Error("expected ok=false when no claims set")
	}
}
