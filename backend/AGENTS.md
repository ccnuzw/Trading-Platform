# AGENTS.md — backend

Trading Platform 的后端基础服务规则。详细公共规范见 `../docs/standards/`。

## 技术栈

- Go 1.26，模块名 `github.com/ccnuzw/trading-platform`
- Gin HTTP 服务
- GORM + pgx + PostgreSQL 16
- go-redis v9
- Viper 配置，支持 YAML 和 `APP_` 环境变量覆盖
- 标准库 `log/slog`
- 自研 HS256 JWT + bcrypt
- 标准库 `testing` + `net/http/httptest`
- golangci-lint v2

## 当前范围

后端当前提供平台基础能力：

- 健康检查与就绪探活。
- PostgreSQL / Redis 连接和迁移。
- 注册、登录、个人资料、密码、角色和令牌管理。
- 管理端用户管理。
- 模型供应商、模型目录和用户模型偏好。
- 操作审计。

推演领域已接入首期玉米基差销售推演（`internal/model/simulation`、`internal/service/simulation`、`internal/handler/simulation`）。首期实现范围见 [平台总体设计](../docs/design/平台总体设计/平台总体设计.md) 和 [玉米采购与套保推演](../docs/design/玉米采购与套保推演/玉米采购与套保推演.md)。

行情查询领域已接入服务端适配合同、查询服务与本地固定响应适配器（`internal/model/market`、`internal/service/market`、`internal/handler/market`、`internal/market/fixture`），来源通过 `market.sources` 配置。真实供应商待业务选定后实现同一 `Provider.QueryQuotes` 合同并替换配置，不改推演核心。设计见 [第三方数据与内置 Agent](../docs/design/第三方数据与内置Agent/第三方数据与内置Agent.md)。

## 目录结构

```text
backend/
├── cmd/server/            # 服务入口
├── cmd/migrate/           # 迁移命令
├── migrations/            # 版本化 SQL，编译时内嵌
├── configs/               # 配置样例和本地覆盖
└── internal/
    ├── config/            # 配置加载
    ├── initialize/        # 依赖组装、数据库、缓存和优雅退出
    ├── router/             # 路由与中间件分组
    ├── middleware/         # 请求 ID、日志、恢复、CORS、鉴权、限流
    ├── handler/            # 参数绑定、service 调用、统一响应
    ├── service/            # 业务规则与依赖接口
    ├── repository/         # 数据访问与事务
    ├── cache/              # Redis 能力
    ├── model/              # 表模型和请求 / 响应结构
    ├── migration/          # 迁移执行器
    ├── agent/llm/          # 模型协议适配和模型目录
    ├── pkg/                # 错误、响应、日志、令牌等通用包
    └── tests/              # 外部测试包
```

请求链路：

```text
router → middleware → handler → service → repository / cache → PostgreSQL / Redis
```

## 业务领域规则

首期推演按一个领域接入，负责校验输入、执行纯计算和比较结果。金额、价格与数量的单位在类型或字段说明中明确。核心计算只读取输入与规则版本，HTTP 适配、网络、持久化和模型调用留在计算边界外。首期同步推演直接接收完整输入，无需添加存储层。

如后续领域需要跨服务协作，由 service 声明接口并在 `internal/initialize/app.go` 组装。领域服务不得直接依赖其他领域的 repository 实现。数据库查询结果不得把 `*sql.Rows` 泄漏到 service。

## 硬性规则

### 架构

1. service 不 import Gin、GORM、repository 或 cache。
2. handler 不 import repository、cache 或 GORM。
3. model 不 import任何 `internal` 包。
4. 依赖只在 `internal/initialize/app.go` 手动组装，不引入 DI 框架。
5. 事务只通过 repository 的 `WithTx(ctx, fn)` 开启，事务内不做网络 I/O。
6. handler 只使用 `internal/pkg/response` 的 `OK`、`OKPage`、`Accepted` 和 `Fail`。
7. 用户数据查询必须带用户条件，资源不存在和不属于当前用户统一返回不存在。
8. `context.Context` 作为第一个参数一路传递，只有初始化和后台 goroutine 可以创建根 context。

这些约束由 `.golangci.yml`、代码 review 和测试共同检查。

### 错误与日志

- 业务错误只在 service 产生，并使用 `internal/pkg/errcode`。
- 下层错误用 `%w` 包装，判断使用 `errors.Is` / `errors.As`。
- HTTP 边界统一记录请求日志，service 不记录“即将返回”的重复日志。
- 已发布的通用错误码不修改，新领域使用尚未占用的号段。
- 内部错误细节不能透传给用户。

### 鉴权

- 需要登录的路由必须注册到 `middleware.Auth` 包裹的 `authed` 分组。
- 密码只存 bcrypt 哈希，不写入 JSON。
- 用户不存在和密码错误使用相同错误。
- JWT 密钥来自配置，非 debug 环境必须注入且长度至少 32 字节。
- 用户身份由 handler 从请求上下文取出后传给 service，service 不读取 Gin 上下文。

### 数据库

- 数据库结构只由 `backend/migrations/` 的 SQL 决定。
- 已发布迁移永远不改、不删、不改名，修正只能新增迁移。
- 新表、索引和约束必须在同一变更中提供迁移与测试。
- 迁移文件名必须唯一、可排序并通过迁移器校验。

### 测试与注释

- 新接口覆盖成功、参数错误和主要业务错误。
- service 使用表驱动测试，有持久化依赖时使用 fake repository。
- handler 使用 `httptest` 验证 HTTP 行为。
- 导出符号使用中文注释并以符号名开头。
- service 的复杂步骤、降级和错误转换写清原因。

## 新增领域的顺序

1. 在 `docs/design/<主题>/` 写清边界、状态、数据合同、失败条件和分期。
2. 定义领域模型、单位和状态转移。
3. 定义接口。需要持久化时再设计迁移、用户隔离和幂等。
4. 在对应子包实现所需的 model、service、handler 和数据访问。
5. 在 `initialize/app.go` 注入依赖，在 `router.go` 注册路由。
6. 先写 service / handler 测试，再完成实现和集成检查。
7. 更新根 README、backend README 和设计索引。

## 提交前检查

```bash
make fmt
make lint
make test
```

从仓库根目录也可以运行：

```bash
bash scripts/check.sh backend
```

不要用 `--no-verify`、`commit -n` 或空的 hooksPath 绕过检查。提交、推送、部署和发版需要用户明确指令。

## 常用命令

```bash
make run
make build
make test
make test-race
make fmt
make lint
make tidy
make db-up
make db-down
make migrate-up
make migrate-status
```
