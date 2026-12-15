# backend

Trading Platform 的 Go + Gin 后端基础服务。当前只提供平台基础能力，交易模拟领域将在产品设计确认后接入。

## 当前范围

- 健康检查与就绪探活。
- PostgreSQL / Redis 连接与版本化迁移。
- 注册、登录、JWT、令牌吊销和登录限流。
- 用户资料、密码和角色管理。
- 管理端用户管理。
- 模型供应商、模型目录和用户模型偏好管理。
- 操作审计。

当前不包含交易模拟、行情、商品、采购、套保、库存、现金流、风险评分或复盘接口。

## 技术栈

| 项 | 选择 |
| --- | --- |
| 语言 | Go 1.26 |
| 模块 | `github.com/ccnuzw/trading-platform` |
| Web | Gin |
| ORM | GORM + pgx / PostgreSQL 16 |
| 缓存 | go-redis v9 |
| 配置 | Viper，YAML + `APP_` 环境变量覆盖 |
| 日志 | 标准库 `log/slog` |
| 迁移 | 内嵌 SQL、自研执行器、advisory lock、checksum、只向前 |
| 鉴权 | HS256 JWT + bcrypt |
| 测试 | 标准库 `testing` + `httptest` |
| 检查 | golangci-lint v2 |

## 快速开始

在仓库根目录运行：

```bash
bash scripts/dev.sh
```

只调后端时：

```bash
make db-up
cp configs/config.example.yaml configs/config.local.yaml
make migrate-up
make run
```

健康检查：

```bash
curl -s http://127.0.0.1:8080/health
curl -s http://127.0.0.1:8080/ready
```

没有数据库配置也可以启动基础 HTTP 服务。数据库相关功能和鉴权路由会按当前配置状态决定是否注册。

## 配置

配置文件默认使用 `configs/config.example.yaml`，本地覆盖放在同目录的 `config.local.yaml`，该文件不应提交。

| 键 | 说明 |
| --- | --- |
| `server.port` | HTTP 监听端口 |
| `server.mode` | `debug` 或 `release` |
| `database.dsn` | PostgreSQL 连接串 |
| `database.auto_migrate` | 是否在启动时执行未完成迁移 |
| `redis.enabled` | 是否连接 Redis |
| `auth.secret` | JWT 签名密钥，非 debug 必须注入且至少 32 字节 |
| `auth.issuer` | `trading-platform` |
| `security.encryption_key` | 模型供应商敏感字段加密主密钥 |
| `log.level` | 日志级别 |
| `log.format` | `json` 或 `text` |

环境变量示例：

```bash
APP_SERVER_PORT=9000
APP_DATABASE_DSN='host=127.0.0.1 port=15432 user=postgres password=postgres dbname=trading_platform sslmode=disable'
```

## 接口范围

| 方法 | 路径 | 鉴权 | 说明 |
| --- | --- | --- | --- |
| GET | `/health` | 否 | 进程存活检查 |
| GET | `/ready` | 否 | 数据库和缓存就绪检查 |
| POST | `/api/v1/auth/register` | 否 | 注册并登录 |
| POST | `/api/v1/auth/login` | 否 | 登录 |
| GET | `/api/v1/auth/profile` | 是 | 当前用户资料 |
| PATCH | `/api/v1/auth/profile` | 是 | 修改资料 |
| POST | `/api/v1/auth/password` | 是 | 修改密码 |
| POST | `/api/v1/auth/logout-all` | 是 | 吊销全部令牌 |
| `/api/v1/admin/users/*` | 管理员 | 用户管理 |
| `/api/v1/admin/model-providers/*` | 管理员 | 模型供应商和模型目录 |
| `/api/v1/admin/audit-logs/*` | 管理员 / 超级管理员 | 操作审计 |
| `/api/v1/models` | 是 | 可用模型列表 |
| `/api/v1/auth/model-preference` | 是 | 当前用户模型偏好 |

交易模拟领域接口暂不注册。新领域需要先在 `docs/design/` 完成设计记录，再按后端分层规则实现。

## 目录

```text
backend/
├── cmd/server/              # 服务入口
├── cmd/migrate/             # 迁移命令
├── configs/                 # 配置样例和本地覆盖
├── migrations/              # 只向前的 SQL 迁移
└── internal/
    ├── config/              # 配置加载
    ├── initialize/          # 依赖组装
    ├── router/              # 路由和中间件
    ├── middleware/          # 请求、日志、恢复、鉴权、限流
    ├── handler/             # HTTP 适配
    ├── service/             # 业务逻辑
    ├── repository/          # 数据访问
    ├── cache/               # Redis 能力
    ├── model/               # 表模型和请求结构
    ├── migration/           # 迁移执行器
    ├── agent/llm/           # 模型协议适配和目录
    └── pkg/                 # 通用错误、响应、日志、令牌等
```

未来模拟业务按领域建立子包，例如 `internal/model/simulation`、`internal/service/risk`，不复制一套商品专属后端。

## 检查

```bash
make fmt
make lint
make test
```

跨端检查从仓库根目录执行 `bash scripts/check.sh backend`。
