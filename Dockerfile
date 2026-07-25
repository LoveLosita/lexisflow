# Dockerfile —— lexisflow 后端多阶段构建
# builder 阶段用 golang:1.26-alpine 编译，runtime 阶段基于 alpine 精简镜像

# ============================================================
# Stage 1: builder
# ============================================================
FROM golang:1.26-alpine AS builder

# 国内 Go module proxy，避免无 VPN 时拉依赖失败
ENV GOPROXY=https://goproxy.cn,direct
# 纯 Go 二进制，无需 CGO
ENV CGO_ENABLED=0
ENV GOOS=linux

WORKDIR /build

# 先复制 go.mod / go.sum，利用层缓存加速依赖下载
COPY backend/go.mod backend/go.sum ./
RUN go mod download

# 复制 backend 源码到 /build 下（保持 cmd/lexisflow 路径不变）
COPY backend/ ./

# 编译二进制到 /build/lexisflow
RUN go build -o lexisflow ./cmd/lexisflow

# ============================================================
# Stage 2: runtime
# ============================================================
FROM alpine:latest

# ca-certificates：HTTPS 请求需要；tzdata：时区支持
RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

# 仅复制构建产物，不带源码与 .git
COPY --from=builder /build/lexisflow ./

ENTRYPOINT ["./lexisflow"]
