//go:build integration

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LoveLosita/lexisflow/internal/testutil"
)

// TestRedisCache_Set_Get 验证 Set 后 Get 返回相同 value。
func TestRedisCache_Set_Get(t *testing.T) {
	client := testutil.SetupRedis(t)
	cache := NewRedisCache(client, time.Hour)

	ctx := context.Background()
	key := "test:set:get"
	value := `{"id":1,"title":"Hello"}`

	if err := cache.Set(ctx, key, value, 0); err != nil {
		t.Fatalf("Set 失败: %v", err)
	}

	got, err := cache.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get 失败: %v", err)
	}
	if got != value {
		t.Errorf("Get = %q, want %q", got, value)
	}
}

// TestRedisCache_Get_NotFound 验证未 Set 的 key Get 返回 redis.Nil。
func TestRedisCache_Get_NotFound(t *testing.T) {
	client := testutil.SetupRedis(t)
	cache := NewRedisCache(client, time.Hour)

	ctx := context.Background()
	_, err := cache.Get(ctx, "nonexistent:key")
	if !errors.Is(err, redis.Nil) {
		t.Errorf("未 Set 的 key 应返回 redis.Nil, got: %v", err)
	}
}

// TestRedisCache_Del 验证 Set 后 Del 再 Get 返回 redis.Nil。
func TestRedisCache_Del(t *testing.T) {
	client := testutil.SetupRedis(t)
	cache := NewRedisCache(client, time.Hour)

	ctx := context.Background()
	key := "test:del"

	if err := cache.Set(ctx, key, "v", 0); err != nil {
		t.Fatalf("Set 失败: %v", err)
	}
	if err := cache.Del(ctx, key); err != nil {
		t.Fatalf("Del 失败: %v", err)
	}

	_, err := cache.Get(ctx, key)
	if !errors.Is(err, redis.Nil) {
		t.Errorf("Del 后 Get 应返回 redis.Nil, got: %v", err)
	}
}

// TestRedisCache_TTL 验证短 TTL 过期后 Get 返回 redis.Nil。
func TestRedisCache_TTL(t *testing.T) {
	client := testutil.SetupRedis(t)
	cache := NewRedisCache(client, time.Hour)

	ctx := context.Background()
	key := "test:ttl"

	if err := cache.Set(ctx, key, "v", 1*time.Second); err != nil {
		t.Fatalf("Set 失败: %v", err)
	}

	// 等待超过 TTL
	time.Sleep(1500 * time.Millisecond)

	_, err := cache.Get(ctx, key)
	if !errors.Is(err, redis.Nil) {
		t.Errorf("TTL 过期后 Get 应返回 redis.Nil, got: %v", err)
	}
}
