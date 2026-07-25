package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// TestLogger_FieldsAndLevels 验证日志字段与按状态码分级。
func TestLogger_FieldsAndLevels(t *testing.T) {
	cases := []struct {
		name       string
		path       string
		handler    func(c *gin.Context)
		wantLevel  zapcore.Level
		wantStatus int
	}{
		{
			name:       "200 -> Info",
			path:       "/ok",
			handler:    func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) },
			wantLevel:  zapcore.InfoLevel,
			wantStatus: 200,
		},
		{
			name:       "404 -> Warn",
			path:       "/notfound",
			handler:    func(c *gin.Context) { c.JSON(http.StatusNotFound, gin.H{"err": "nf"}) },
			wantLevel:  zapcore.WarnLevel,
			wantStatus: 404,
		},
		{
			name:       "500 -> Error",
			path:       "/err",
			handler:    func(c *gin.Context) { c.JSON(http.StatusInternalServerError, gin.H{"err": "x"}) },
			wantLevel:  zapcore.ErrorLevel,
			wantStatus: 500,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			core, recorded := observer.New(zap.DebugLevel)
			logger := zap.New(core)

			r := gin.New()
			r.Use(Logger(logger))
			r.GET(tc.path, tc.handler)

			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tc.wantStatus)
			}

			logs := recorded.FilterMessage("http request").All()
			if len(logs) != 1 {
				t.Fatalf("expected 1 log, got %d", len(logs))
			}
			entry := logs[0]
			if entry.Level != tc.wantLevel {
				t.Errorf("level = %v, want %v", entry.Level, tc.wantLevel)
			}

			// 验证字段存在性
			fields := make(map[string]zapcore.Field)
			for _, f := range entry.Context {
				fields[f.Key] = f
			}
			for _, key := range []string{"method", "path", "status", "latency_ms", "client_ip"} {
				if _, ok := fields[key]; !ok {
					t.Errorf("missing field %q in log", key)
				}
			}
		})
	}
}

// TestLogger_QueryString 验证 path 字段包含 query string。
func TestLogger_QueryString(t *testing.T) {
	core, recorded := observer.New(zap.DebugLevel)
	logger := zap.New(core)

	r := gin.New()
	r.Use(Logger(logger))
	r.GET("/search", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/search?q=hello&page=1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	logs := recorded.FilterMessage("http request").All()
	if len(logs) != 1 {
		t.Fatalf("expected 1 log, got %d", len(logs))
	}
	var pathField zapcore.Field
	for _, f := range logs[0].Context {
		if f.Key == "path" {
			pathField = f
			break
		}
	}
	if pathField.String != "/search?q=hello&page=1" {
		t.Errorf("path = %q, want /search?q=hello&page=1", pathField.String)
	}
}
