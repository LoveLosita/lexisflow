//go:build integration

package testutil

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
)

// SetupRedis 启动一个 Redis 容器，返回连接到该容器的 *redis.Client。
//
// 容器在测试结束（t.Cleanup）时自动终止。
// 每个测试用例调用一次，确保测试间数据完全隔离。
func SetupRedis(t *testing.T) *redis.Client {
	t.Helper()
	ctx := context.Background()

	container, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Fatalf("启动 redis 容器失败: %v", err)
	}

	t.Cleanup(func() {
		_ = container.Terminate(ctx)
	})

	connStr, err := container.ConnectionString(ctx)
	if err != nil {
		t.Fatalf("获取 redis 连接字符串失败: %v", err)
	}

	client := redis.NewClient(&redis.Options{
		Addr: connStr,
	})

	// ping 一次验证连接可用
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		t.Fatalf("ping redis 失败: %v", err)
	}

	return client
}
