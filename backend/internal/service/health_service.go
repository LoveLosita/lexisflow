// Package service 实现业务逻辑层。
//
// 三层分层约定：
//   - controller: HTTP 入口，参数解析与响应封装
//   - service:    业务逻辑（本包）
//   - repository: 数据访问
//
// 依赖方向：controller → service → repository
package service

import (
	"context"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// HealthStatus 表示健康检查结果。
//
// DB / Redis 字段值为 "ok" 或 "fail"；
// status 在任一依赖失败时为 "degraded"，全部正常时为 "ok"。
type HealthStatus struct {
	Status string `json:"status"`
	DB     string `json:"db"`
	Redis  string `json:"redis"`
}

// HealthService 定义健康检查的业务逻辑接口。
type HealthService interface {
	Check(ctx context.Context) HealthStatus
}

type healthService struct {
	db    *gorm.DB
	redis *redis.Client
}

// NewHealthService 构造一个 HealthService 实现。
//
// 依赖 *gorm.DB 和 *redis.Client 用于 ping 检查，
// 由 fx 在装配阶段注入（database.NewMySQL / database.NewRedis 提供）。
func NewHealthService(db *gorm.DB, redis *redis.Client) HealthService {
	return &healthService{db: db, redis: redis}
}

// Check 执行健康检查。
//
// ping DB（通过 sqlDB.PingContext）与 Redis（client.Ping），
// 任一失败对应字段置为 "fail"，status 置为 "degraded"。
// ping 失败不返回 error，仍以 200 响应，由调用方根据字段判断健康状态。
func (s *healthService) Check(ctx context.Context) HealthStatus {
	status := HealthStatus{
		Status: "ok",
		DB:     "ok",
		Redis:  "ok",
	}

	// ping DB：先取 *sql.DB 再 PingContext
	if sqlDB, err := s.db.DB(); err != nil {
		status.DB = "fail"
		status.Status = "degraded"
	} else if err := sqlDB.PingContext(ctx); err != nil {
		status.DB = "fail"
		status.Status = "degraded"
	}

	// ping Redis
	if err := s.redis.Ping(ctx).Err(); err != nil {
		status.Redis = "fail"
		status.Status = "degraded"
	}

	return status
}
