//go:build integration

// Package testutil 提供集成测试共用的容器启动辅助函数。
//
// 所有函数都通过 testcontainers-go 启动真实容器，
// 并通过 t.Cleanup 注册容器终止逻辑，确保测试间数据完全隔离。
// 文件用 //go:build integration 标签隔离，默认 go build / go test 不编译，
// 仅在 go test -tags=integration 时参与编译。
package testutil

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	tcmysql "github.com/testcontainers/testcontainers-go/modules/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// migrationsFilename 是初始 schema 文件名，位于 backend/migrations/ 下。
const migrationsFilename = "000001_init_schema.up.sql"

// SetupMySQL 启动一个 MySQL 8.0 容器，执行初始 schema，返回连接到该容器的 *gorm.DB。
//
// 容器在测试结束（t.Cleanup）时自动终止。
// 每个测试用例调用一次，确保测试间数据完全隔离。
//
// schema 文件路径基于本文件位置定位，不依赖测试运行时的工作目录。
func SetupMySQL(t *testing.T) *gorm.DB {
	t.Helper()

	ctx := context.Background()

	// 启动 MySQL 8.0 容器，固定账号密码与库名
	container, err := tcmysql.Run(ctx, "mysql:8.0",
		tcmysql.WithDatabase("lexisflow_test"),
		tcmysql.WithUsername("test"),
		tcmysql.WithPassword("test"),
	)
	if err != nil {
		t.Fatalf("启动 mysql 容器失败: %v", err)
	}

	t.Cleanup(func() {
		_ = container.Terminate(ctx)
	})

	// DSN 附加 multiStatements=true 以便一次性执行多语句 schema 文件
	dsn, err := container.ConnectionString(ctx,
		"charset=utf8mb4&parseTime=True&loc=Local&multiStatements=true")
	if err != nil {
		t.Fatalf("获取 mysql 连接字符串失败: %v", err)
	}

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		PrepareStmt: true,
	})
	if err != nil {
		t.Fatalf("打开 gorm 连接失败: %v", err)
	}

	// 读取并执行初始 schema
	schemaPath := locateMigrationsFile(t)
	sqlBytes, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("读取 schema 文件失败 (%s): %v", schemaPath, err)
	}
	if err := db.Exec(string(sqlBytes)).Error; err != nil {
		t.Fatalf("执行 schema 失败: %v", err)
	}

	return db
}

// locateMigrationsFile 基于本文件位置定位 migrations 目录下的 schema 文件。
//
// 本文件位于 backend/internal/testutil/mysql.go，
// schema 文件位于 backend/migrations/000001_init_schema.up.sql，
// 即本文件向上两级（testutil -> internal -> backend）再进入 migrations 目录。
// 用 runtime.Caller 而非相对路径，避免依赖测试运行时工作目录。
func locateMigrationsFile(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法获取当前文件路径")
	}
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "migrations", migrationsFilename)
}
