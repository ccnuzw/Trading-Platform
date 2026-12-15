# 后端常用命令。没装 make 时，直接跑注释里的命令。
# 限额：函数 <= 80 行 / <= 50 条语句 / 认知复杂度 <= 20（R1）。

GO ?= go
GOLANGCI_LINT ?= golangci-lint
LINT_VERSION ?= v2.14.0
BIN ?= bin/server
PKG ?= ./...
# 增量检查基线：取当前分支和 master 的共同祖先，其次取 HEAD。首次提交前没有基线。
BASE ?= $(shell git merge-base HEAD master 2>/dev/null || git rev-parse --verify HEAD 2>/dev/null)
VERSION ?= $(shell cat ../VERSION 2>/dev/null || echo dev)
# Docker Desktop 的 CLI 不一定在 PATH 里（macOS 装在 /usr/local/bin），这里自动兜底。
DOCKER ?= $(shell command -v docker 2>/dev/null || echo /usr/local/bin/docker)
DEV_COMPOSE ?= ../docker-compose.dev.yml

.PHONY: run build test test-race fmt lint lint-all tidy tools db-up db-down db-logs migrate-up migrate-status

## run: go run ./cmd/server -c configs/config.example.yaml
run:
	$(GO) run ./cmd/server -c configs/config.example.yaml

## build: 编译到 bin/server，用 ldflags 注入版本号
build:
	$(GO) build -trimpath -ldflags "-s -w -X github.com/ccnuzw/trading-platform/internal/pkg/version.Version=$(VERSION)" -o $(BIN) ./cmd/server

## test: go test ./...
test:
	$(GO) test $(PKG)

## test-race: 涉及 goroutine / worker / ws / 缓存的改动必须跑
test-race:
	$(GO) test -race $(PKG)

## fmt: golangci-lint fmt（gofmt + goimports，本地包前缀 github.com/ccnuzw/trading-platform）
fmt:
	$(GOLANGCI_LINT) fmt $(PKG)

## lint: 有基线查增量，首次提交前查全量
lint:
	$(GOLANGCI_LINT) run $(if $(BASE),--new-from-merge-base=$(BASE)) $(PKG)

## lint-all: 全量检查，用于跟踪存量问题
lint-all:
	$(GOLANGCI_LINT) run $(PKG)

## tidy: go mod tidy
tidy:
	$(GO) mod tidy

## tools: 安装固定版本的 golangci-lint
tools:
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(LINT_VERSION)

## db-up: 起开发用的 PostgreSQL 与 Redis（容器在仓库根，数据落在 Docker 卷里）
db-up:
	$(DOCKER) compose -f $(DEV_COMPOSE) up -d

## db-down: 停掉开发依赖，保留数据卷（要清库自己加 -v，会丢数据）
db-down:
	$(DOCKER) compose -f $(DEV_COMPOSE) down

## db-logs: 跟踪数据库与缓存日志
db-logs:
	$(DOCKER) compose -f $(DEV_COMPOSE) logs -f

## migrate-up: 执行未跑过的迁移；服务启动时也会跑（database.auto_migrate）
migrate-up:
	$(GO) run ./cmd/migrate -c configs/config.example.yaml up

## migrate-status: 只读查看每个迁移的执行状态，可以对着生产库跑
migrate-status:
	$(GO) run ./cmd/migrate -c configs/config.example.yaml status
