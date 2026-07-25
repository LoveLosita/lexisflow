package database

// 本文件用于强制保留 golang-migrate 依赖在 go.mod 中。
//
// 当前阶段迁移通过外部 `migrate` CLI 完成（见 Makefile 的 migrate-up/migrate-down 目标），
// 程序内不调用迁移逻辑。但 spec 要求将 golang-migrate 作为依赖引入便于后续程序化调用，
// 此处 blank import 确保依赖在 go.mod 中保留，go mod tidy 不会将其移除。
//
// 后续若需在程序内触发迁移（如启动时自动 migrate up），可直接 import
// github.com/golang-migrate/migrate/v4 及其 database/source 子包。
import _ "github.com/golang-migrate/migrate/v4"
