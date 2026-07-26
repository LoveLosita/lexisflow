// Package config 负责加载应用配置。
//
// 配置来源优先级（从低到高）：
//  1. 代码内置默认值
//  2. 配置文件 config/config.yaml
//  3. 环境变量（前缀 LEXISFLOW_，分段符 _，例如 LEXISFLOW_HTTP_PORT）
package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

// Config 是应用全局配置的根结构。
type Config struct {
	App   AppConfig   `mapstructure:"app"`
	HTTP  HTTPConfig  `mapstructure:"http"`
	MySQL MySQLConfig `mapstructure:"mysql"`
	Redis RedisConfig `mapstructure:"redis"`
	JWT   JWTConfig   `mapstructure:"jwt"`
	Cache CacheConfig `mapstructure:"cache"`
	Admin AdminConfig `mapstructure:"admin"`
	Media MediaConfig `mapstructure:"media"`
}

type AppConfig struct {
	Name        string `mapstructure:"name"`
	Environment string `mapstructure:"environment"` // dev | production
}

type HTTPConfig struct {
	Port            int `mapstructure:"port"`
	ShutdownTimeout int `mapstructure:"shutdown_timeout"` // 单位：秒
}

type MySQLConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	Database string `mapstructure:"database"`
}

type RedisConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

// JWTConfig 是 JWT 认证相关配置。
// TTL 用时长字符串（如 "24h"），由调用方通过 time.ParseDuration 解析，
// 保留字符串形式以便 viper 直接映射、配置文件可读。
type JWTConfig struct {
	Secret string `mapstructure:"secret"` // HS256 签名密钥；生产环境必须通过环境变量注入
	TTL    string `mapstructure:"ttl"`    // token 过期时长，如 "24h"
}

// CacheConfig 是 Redis 缓存的通用配置。
// TTL 用时长字符串（如 "168h"），与 JWTConfig.TTL 保持一致的配置风格。
type CacheConfig struct {
	TTL string `mapstructure:"ttl"` // 缓存默认过期时长，如 "168h"（7 天）
}

// AdminConfig 用于启动时初始化管理员账户。
// 仅在 users 表为空时生效（参见 AuthService.InitAdminIfNeeded）。
// 生产环境应通过环境变量注入密码，避免明文落盘到 config.yaml。
type AdminConfig struct {
	Username string `mapstructure:"username"` // 管理员用户名
	Password string `mapstructure:"password"` // 管理员初始密码明文，仅在初始化时使用，之后丢弃
}

// MediaConfig 是媒体文件存储配置。
// UploadPath 为文件落盘根目录，相对于 backend 工作目录（默认 ./uploads）。
// 由 MediaService.Upload 使用：MkdirAll + 文件写入此目录。
type MediaConfig struct {
	UploadPath string `mapstructure:"upload_path"`
}

// Load 从给定路径加载配置文件；文件不存在时退化为默认值 + 环境变量。
func Load(path string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetEnvPrefix("LEXISFLOW")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	// 显式 BindEnv 嵌套字段，让 Unmarshal 能读到环境变量。
	// 原因：viper 的 AutomaticEnv 只在 v.Get(key) 时生效，
	// Unmarshal 不会自动触发 AutomaticEnv 的查找，必须显式绑定。
	// 环境变量名规则：前缀 LEXISFLOW_ + 结构体路径（用 _ 分段），全大写。
	for _, key := range []string{
		"app.name",
		"app.environment",
		"http.port",
		"http.shutdown_timeout",
		"mysql.host",
		"mysql.port",
		"mysql.user",
		"mysql.password",
		"mysql.database",
		"redis.host",
		"redis.port",
		"redis.password",
		"redis.db",
		"jwt.secret",
		"jwt.ttl",
		"cache.ttl",
		"admin.username",
		"admin.password",
		"media.upload_path",
	} {
		_ = v.BindEnv(key)
	}

	// 内置默认值，保证缺失配置时也能启动
	v.SetDefault("app.name", "lexisflow")
	v.SetDefault("app.environment", "dev")
	v.SetDefault("http.port", 8081)
	v.SetDefault("http.shutdown_timeout", 10)
	v.SetDefault("mysql.port", 3306)
	v.SetDefault("redis.port", 6379)
	v.SetDefault("redis.db", 0)
	v.SetDefault("jwt.ttl", "24h")          // JWT 默认 24 小时过期
	v.SetDefault("jwt.secret", "")          // 默认空，生产环境必须通过环境变量注入
	v.SetDefault("cache.ttl", "168h")       // 缓存默认 7 天过期（事件驱动失效为主，TTL 仅兜底）
	v.SetDefault("admin.username", "admin") // 默认管理员用户名
	v.SetDefault("admin.password", "")      // 默认空，生产环境必须通过环境变量注入
	v.SetDefault("media.upload_path", "./uploads") // 媒体文件落盘根目录，相对 backend 工作目录

	if err := v.ReadInConfig(); err != nil {
		// SetConfigFile 指定具体文件时，缺失返回 *fs.PathError；
		// SetConfigName+AddConfigPath 时返回 ConfigFileNotFoundError。
		// 两种情况都视为"配置文件缺失"，退化为默认值 + 环境变量。
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("read config: %w", err)
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}
	return &cfg, nil
}
