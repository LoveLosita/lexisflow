package service

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// health_service 的 Check 依赖 *gorm.DB 与 *redis.Client 两个具体类型，
// 无法用接口 mock。这里通过构造"连不上"的实例来覆盖 fail 分支：
//   - *gorm.DB：用 sql.Open 拿到一个指向无效地址的 *sql.DB，再用
//     mysql.New(mysql.Config{Conn: sqlDB}) 包装为 *gorm.DB。gorm.Open
//     不会主动 ping（SkipInitializeWithVersion 跳过版本探测），真正
//     的连接发生在 Check 调用 sqlDB.PingContext 时，必然失败。
//   - *redis.Client：指向无效地址 + 短 DialTimeout，Ping 立即失败。
//
// "全部 ok" 的成功路径需要真实 MySQL/Redis，留给 Task 18 的 testcontainers
// 集成测试覆盖，本单元测试只验证 fail 降级逻辑。
//
// 端口 1 是 privileged port，通常无服务监听，连接会立即被拒绝（非超时），
// 保证测试快速且不依赖网络环境。

// newFailingGormDB 构造一个 Ping 必失败的 *gorm.DB。
func newFailingGormDB(t *testing.T) *gorm.DB {
	t.Helper()
	sqlDB, err := sql.Open("mysql", "root:@tcp(127.0.0.1:1)/nonexistent?timeout=200ms")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		// gorm.Open 默认会调用 ConnPool.Ping() 探活，这会触发实际连接导致
		// gorm.Open 失败。禁用自动 ping，让连接延迟到 Check 调用
		// sqlDB.PingContext 时才发生（届时失败，覆盖 fail 分支）。
		DisableAutomaticPing: true,
	})
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}
	return db
}

// newFailingRedisClient 构造一个 Ping 必失败的 *redis.Client。
// MaxRetries=0 禁用重试，避免默认 5 次重试拖慢测试。
func newFailingRedisClient() *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:        "127.0.0.1:1",
		DialTimeout: 100 * time.Millisecond,
		MaxRetries:  0,
	})
}

func TestHealthService_CheckAllFail(t *testing.T) {
	db := newFailingGormDB(t)
	rdb := newFailingRedisClient()
	t.Cleanup(func() { rdb.Close() })

	svc := NewHealthService(db, rdb)
	status := svc.Check(context.Background())

	if status.Status != "degraded" {
		t.Errorf("expected status=degraded when all deps fail, got %q", status.Status)
	}
	if status.DB != "fail" {
		t.Errorf("expected db=fail, got %q", status.DB)
	}
	if status.Redis != "fail" {
		t.Errorf("expected redis=fail, got %q", status.Redis)
	}
}

func TestHealthService_CheckRedisFail(t *testing.T) {
	db := newFailingGormDB(t)
	rdb := newFailingRedisClient()
	t.Cleanup(func() { rdb.Close() })

	// 这里 DB 与 Redis 都构造为失败（无法在单元测试中提供可用 MySQL），
	// 重点断言 Redis fail 时 status=degraded；DB fail 分支由 CheckAllFail 覆盖。
	svc := NewHealthService(db, rdb)
	status := svc.Check(context.Background())

	if status.Redis != "fail" {
		t.Errorf("expected redis=fail, got %q", status.Redis)
	}
	if status.Status != "degraded" {
		t.Errorf("expected status=degraded, got %q", status.Status)
	}
}

// TestNewHealthService 验证构造函数返回非 nil（覆盖构造函数语句）。
func TestNewHealthService(t *testing.T) {
	db := newFailingGormDB(t)
	rdb := newFailingRedisClient()
	t.Cleanup(func() { rdb.Close() })

	svc := NewHealthService(db, rdb)
	if svc == nil {
		t.Fatal("NewHealthService should return non-nil service")
	}
}
