.PHONY: build run tidy fmt vet test frontend-install frontend-dev frontend-build clean migrate-up migrate-down migrate-check

APP_BIN := backend/bin/lexisflow

# ========== 后端 ==========
build:
	@mkdir -p backend/bin
	cd backend && go build -o bin/lexisflow ./cmd/lexisflow

run: build
	./$(APP_BIN)

tidy:
	cd backend && go mod tidy

fmt:
	gofmt -s -w backend/.

vet:
	cd backend && go vet ./...

test:
	cd backend && go test ./...

# ========== 数据库迁移 ==========
# 依赖外部 `migrate` CLI（github.com/golang-migrate/migrate）
# 安装：go install -tags 'mysql' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
# DSN 通过环境变量 LEXISFLOW_MYSQL_DSN 传入，格式：
#   mysql://<user>:<password>@tcp(<host>:<port>)/<dbname>
migrate-check:
	@if [ -z "$$LEXISFLOW_MYSQL_DSN" ]; then \
		echo "Error: LEXISFLOW_MYSQL_DSN environment variable is not set"; \
		echo "Example: export LEXISFLOW_MYSQL_DSN='mysql://lexisflow:pass@tcp(127.0.0.1:3306)/lexisflow'"; \
		exit 1; \
	fi

migrate-up: migrate-check
	migrate -path backend/migrations -database "$$LEXISFLOW_MYSQL_DSN" up

migrate-down: migrate-check
	migrate -path backend/migrations -database "$$LEXISFLOW_MYSQL_DSN" down 1

# ========== 前端 ==========
frontend-install:
	cd frontend && npm install

frontend-dev:
	cd frontend && npm run dev

frontend-build:
	cd frontend && npm run build

# ========== 其他 ==========
clean:
	rm -rf backend/bin
