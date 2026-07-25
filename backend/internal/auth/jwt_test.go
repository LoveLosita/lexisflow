package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// testSigner 构造一个用于测试的 Signer，ttl 可调。
func testSigner(t *testing.T, secret, ttl string) *Signer {
	t.Helper()
	s, err := NewSigner(secret, ttl)
	if err != nil {
		t.Fatalf("NewSigner(%q, %q) err = %v", secret, ttl, err)
	}
	return s
}

// TestNewSigner_InvalidArgs 验证构造函数的参数校验。
func TestNewSigner_InvalidArgs(t *testing.T) {
	cases := []struct {
		name   string
		secret string
		ttl    string
	}{
		{"empty secret", "", "24h"},
		{"invalid ttl", "secret", "abc"},
		{"zero ttl", "secret", "0s"},
		{"negative ttl", "secret", "-1h"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := NewSigner(tc.secret, tc.ttl)
			if err == nil {
				t.Fatalf("expected err, got nil; signer=%v", s)
			}
		})
	}
}

// TestNewSigner_Valid 验证合法参数构造成功。
func TestNewSigner_Valid(t *testing.T) {
	s, err := NewSigner("my-secret-key", "24h")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if s == nil {
		t.Fatal("signer is nil")
	}
}

// TestSigner_GenerateAndParse 验证签发 → 解析往返成功，且 claims 字段一致。
func TestSigner_GenerateAndParse(t *testing.T) {
	s := testSigner(t, "my-secret-key", "1h")

	token, expiresAt, err := s.Generate(42, "alice")
	if err != nil {
		t.Fatalf("Generate err = %v", err)
	}
	if token == "" {
		t.Fatal("token is empty")
	}
	if expiresAt.IsZero() {
		t.Fatal("expiresAt is zero")
	}
	// 过期时间应大约在 1h 后（允许少量时钟偏差）
	if d := time.Until(expiresAt); d < 59*time.Minute || d > 61*time.Minute {
		t.Errorf("expiresAt delta = %v, want ~1h", d)
	}

	claims, err := s.Parse(token)
	if err != nil {
		t.Fatalf("Parse err = %v", err)
	}
	if claims.UserID != 42 {
		t.Errorf("UserID = %d, want 42", claims.UserID)
	}
	if claims.Username != "alice" {
		t.Errorf("Username = %q, want alice", claims.Username)
	}
	if claims.Subject != "alice" {
		t.Errorf("Subject = %q, want alice", claims.Subject)
	}
}

// TestSigner_SignImplementsInterface 验证 Sign 方法与 Generate 行为一致。
func TestSigner_SignImplementsInterface(t *testing.T) {
	s := testSigner(t, "k", "1h")
	token1, _, err := s.Sign(1, "u")
	if err != nil {
		t.Fatalf("Sign err = %v", err)
	}
	token2, _, err := s.Generate(1, "u")
	if err != nil {
		t.Fatalf("Generate err = %v", err)
	}
	// 两次签发内容相同（iat/exp 在同一秒内）
	if token1 != token2 {
		t.Logf("token1=%s", token1)
		t.Logf("token2=%s", token2)
		// 因 iat 精度到秒，可能跨秒导致不同，分别 parse 验证 claims 一致
		c1, err1 := s.Parse(token1)
		c2, err2 := s.Parse(token2)
		if err1 != nil || err2 != nil {
			t.Fatalf("parse err: %v, %v", err1, err2)
		}
		if c1.UserID != c2.UserID || c1.Username != c2.Username {
			t.Errorf("claims differ: %+v vs %+v", c1, c2)
		}
	}
}

// TestSigner_ExpiredToken 验证过期 token 解析返回 ErrTokenExpired。
func TestSigner_ExpiredToken(t *testing.T) {
	s := testSigner(t, "k", "1ms")

	token, _, err := s.Generate(1, "u")
	if err != nil {
		t.Fatalf("Generate err = %v", err)
	}
	// 等待 token 过期
	time.Sleep(10 * time.Millisecond)

	_, err = s.Parse(token)
	if err == nil {
		t.Fatal("expected err for expired token, got nil")
	}
	if !errors.Is(err, jwt.ErrTokenExpired) {
		t.Errorf("err = %v, want wrap jwt.ErrTokenExpired", err)
	}
}

// TestSigner_TamperedToken 验证篡改 token 后签名校验失败。
func TestSigner_TamperedToken(t *testing.T) {
	s := testSigner(t, "k", "1h")
	token, _, err := s.Generate(1, "u")
	if err != nil {
		t.Fatalf("Generate err = %v", err)
	}

	// 修改末尾字符（签名段）
	tampered := token
	last := tampered[len(tampered)-1]
	if last == 'A' {
		tampered = tampered[:len(tampered)-1] + "B"
	} else {
		tampered = tampered[:len(tampered)-1] + "A"
	}

	_, err = s.Parse(tampered)
	if err == nil {
		t.Fatal("expected err for tampered token, got nil")
	}
	// 篡改后不应是过期错误
	if errors.Is(err, jwt.ErrTokenExpired) {
		t.Errorf("err should not be ErrTokenExpired for tampered token, got %v", err)
	}
}

// TestSigner_WrongSecret 验证用不同密钥解析返回错误。
func TestSigner_WrongSecret(t *testing.T) {
	signer := testSigner(t, "secret-A", "1h")
	verifier := testSigner(t, "secret-B", "1h")

	token, _, err := signer.Generate(1, "u")
	if err != nil {
		t.Fatalf("Generate err = %v", err)
	}

	_, err = verifier.Parse(token)
	if err == nil {
		t.Fatal("expected err for wrong secret, got nil")
	}
}

// TestSigner_MalformedToken 验证非 JWT 字符串解析返回错误。
func TestSigner_MalformedToken(t *testing.T) {
	s := testSigner(t, "k", "1h")
	cases := []string{
		"",
		"not-a-jwt",
		"aaa.bbb",         // 缺少第三段
		"aaa.bbb.ccc.ddd", // 多余段
		"a..c",            // 空段
	}
	for _, tc := range cases {
		t.Run(tc, func(t *testing.T) {
			_, err := s.Parse(tc)
			if err == nil {
				t.Fatalf("expected err for %q, got nil", tc)
			}
		})
	}
}

// TestSigner_ParseDifferentStructure 验证用其他算法签发的 token 被拒绝。
func TestSigner_ParseDifferentStructure(t *testing.T) {
	s := testSigner(t, "k", "1h")

	// 用非 HMAC 算法签发（此处用 None 占位测试 alg 校验）
	claims := &Claims{UserID: 1, Username: "u"}
	token := jwt.NewWithClaims(jwt.SigningMethodNone, claims)
	signed, err := token.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("sign with none: %v", err)
	}

	_, err = s.Parse(signed)
	if err == nil {
		t.Fatal("expected err for alg=none, got nil")
	}
	// 错误信息应提示签名算法不匹配
	if !strings.Contains(err.Error(), "signing method") && !strings.Contains(err.Error(), "alg") {
		t.Logf("err = %v", err)
	}
}
