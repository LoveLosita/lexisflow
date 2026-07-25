package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// newObservableLogger 构造一个可捕获日志条目的 zap logger。
func newObservableLogger(t *testing.T) (*zap.Logger, *observer.ObservedLogs) {
	t.Helper()
	core, recorded := observer.New(zap.DebugLevel)
	return zap.New(core), recorded
}

// TestRecovery_Panic 验证 handler panic 时返回 500 + INTERNAL_ERROR，进程不崩溃。
func TestRecovery_Panic(t *testing.T) {
	logger, recorded := newObservableLogger(t)

	r := gin.New()
	r.Use(Recovery(logger))
	r.GET("/boom", func(c *gin.Context) {
		panic("something went wrong")
	})

	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// 进程未崩溃（能走到这里即说明 recover 生效）
	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", w.Code)
	}

	// 响应体应为统一错误结构
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal body %q: %v", w.Body.String(), err)
	}
	if body.Error.Code != "INTERNAL_ERROR" {
		t.Errorf("code = %q, want INTERNAL_ERROR", body.Error.Code)
	}

	// 日志应记录 panic
	logs := recorded.FilterMessage("panic recovered").All()
	if len(logs) != 1 {
		t.Fatalf("expected 1 panic log, got %d", len(logs))
	}
	// 验证 panic 值与堆栈字段存在
	if logs[0].Context[0].Key != "panic" {
		t.Errorf("first field key = %q, want panic", logs[0].Context[0].Key)
	}
	// 找到 stack 字段
	hasStack := false
	for _, f := range logs[0].Context {
		if f.Key == "stack" {
			hasStack = true
			break
		}
	}
	if !hasStack {
		t.Error("log missing stack field")
	}
}

// TestRecovery_NoPanic 验证正常请求不受 Recovery 影响。
func TestRecovery_NoPanic(t *testing.T) {
	logger, _ := newObservableLogger(t)

	r := gin.New()
	r.Use(Recovery(logger))
	r.GET("/ok", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	req := httptest.NewRequest(http.MethodGet, "/ok", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
}

// TestRecovery_PanicAfterWrite 验证 panic 前已写入响应时不重复写入。
func TestRecovery_PanicAfterWrite(t *testing.T) {
	logger, _ := newObservableLogger(t)

	r := gin.New()
	r.Use(Recovery(logger))
	r.GET("/partial", func(c *gin.Context) {
		c.JSON(http.StatusTeapot, gin.H{"partial": true})
		panic("after write")
	})

	req := httptest.NewRequest(http.MethodGet, "/partial", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	// 应保留 handler 已写入的状态码（418），不被 Recovery 覆盖为 500
	if w.Code != http.StatusTeapot {
		t.Errorf("status = %d, want 418 (Teapot, preserved)", w.Code)
	}
}
