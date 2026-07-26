// Package database 负责数据库连接的初始化与管理。
//
// 提供 MySQL（GORM）与 Redis 两个客户端的构造函数，
// 构造函数本身已挂载 fx.Lifecycle hook，可在 app.go 中直接 fx.Provide。
package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/fx"
	"go.uber.org/zap"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/LoveLosita/lexisflow/internal/config"
)

// zapGormLogger 把 zap.Logger 适配为 GORM 的 logger.Interface。
//
// 设计要点：
//   - SQL 与耗时通过结构化字段输出，便于后续按字段过滤；
//   - ErrRecordNotFound 视为业务查询无结果而非系统错误，不打 Error 级别；
//   - 默认 level=Warn，生产环境避免每条 SQL 都打日志。
type zapGormLogger struct {
	log           *zap.Logger
	level         gormlogger.LogLevel
	slowThreshold time.Duration
}

func newZapGormLogger(log *zap.Logger) *zapGormLogger {
	return &zapGormLogger{
		log:           log,
		level:         gormlogger.Warn,
		slowThreshold: 200 * time.Millisecond,
	}
}

// LogMode 切换日志级别，返回新实例避免修改原 logger。
func (l *zapGormLogger) LogMode(level gormlogger.LogLevel) gormlogger.Interface {
	n := *l
	n.level = level
	return &n
}

func (l *zapGormLogger) Info(_ context.Context, msg string, args ...any) {
	l.log.Info(fmt.Sprintf(msg, args...))
}

func (l *zapGormLogger) Warn(_ context.Context, msg string, args ...any) {
	l.log.Warn(fmt.Sprintf(msg, args...))
}

func (l *zapGormLogger) Error(_ context.Context, msg string, args ...any) {
	l.log.Error(fmt.Sprintf(msg, args...))
}

// Trace 是 GORM 每条 SQL 执行后回调的钩子。
func (l *zapGormLogger) Trace(_ context.Context, begin time.Time, fc func() (sql string, rowsAffected int64), err error) {
	elapsed := time.Since(begin)
	sql, rows := fc()

	switch {
	case err != nil && !errors.Is(err, gorm.ErrRecordNotFound):
		l.log.Error("gorm query failed",
			zap.Error(err),
			zap.Duration("elapsed", elapsed),
			zap.Int64("rows", rows),
			zap.String("sql", sql),
		)
	case l.level >= gormlogger.Warn && elapsed > l.slowThreshold:
		l.log.Warn("gorm slow query",
			zap.Duration("elapsed", elapsed),
			zap.Duration("threshold", l.slowThreshold),
			zap.Int64("rows", rows),
			zap.String("sql", sql),
		)
	case l.level >= gormlogger.Info:
		l.log.Debug("gorm query",
			zap.Duration("elapsed", elapsed),
			zap.Int64("rows", rows),
			zap.String("sql", sql),
		)
	}
}

// NewMySQL 构造 *gorm.DB 并通过 fx.Lifecycle 管理生命周期。
//
// 连接池配置：
//   - MaxOpenConns=20、MaxIdleConns=10、ConnMaxLifetime=30m
//   - PrepareStmt=true（启用预编译语句缓存，降低重复查询解析开销）
//
// 启动时 Ping 一次以验证连接可用；失败则返回错误。
// OnStop 时关闭底层连接池，避免连接泄露。
func NewMySQL(
	lc fx.Lifecycle,
	cfg *config.Config,
	logger *zap.Logger,
) (*gorm.DB, error) {
	dsn := fmt.Sprintf(
		"%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local&tls=false",
		cfg.MySQL.User, cfg.MySQL.Password,
		cfg.MySQL.Host, cfg.MySQL.Port,
		cfg.MySQL.Database,
	)

	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger:      newZapGormLogger(logger),
		PrepareStmt: true,
	})
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		// gorm.Open 已建立底层连接但取 *sql.DB 失败，需手动清理避免泄露
		_ = closeDB(db)
		return nil, fmt.Errorf("get sql.DB: %w", err)
	}

	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	// 启动时 Ping 一次，连接不可用直接返回错误让 fx 失败启动
	pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping mysql: %w", err)
	}

	logger.Info("mysql connected",
		zap.String("host", cfg.MySQL.Host),
		zap.Int("port", cfg.MySQL.Port),
		zap.String("database", cfg.MySQL.Database),
	)

	lc.Append(fx.Hook{
		OnStop: func(ctx context.Context) error {
			logger.Info("mysql closing")
			return sqlDB.Close()
		},
	})

	return db, nil
}

// closeDB 是辅助函数，用于错误路径下尽力关闭底层连接。
// 取 db.DB() 失败时仍需通过 gorm 接口尝试释放资源。
func closeDB(db *gorm.DB) error {
	if sqlDB, err := db.DB(); err == nil {
		return sqlDB.Close()
	}
	return nil
}
