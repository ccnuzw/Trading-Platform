# 开发指南

Trading Platform 当前处于平台初始化阶段。本文说明如何启动通用底座、运行检查和开始新的领域设计。具体产品方向见 [平台总体设计](design/平台总体设计/平台总体设计.md)。

## 环境要求

| 项 | 版本 |
| --- | --- |
| Go | 1.26+ |
| Bun | 1.4+ |
| Node | 22+ |
| Docker | Docker Compose v2 |
| Make | 后端本地检查 |

## 本地开发

日常开发：

```bash
bash scripts/dev.sh
```

脚本会：

1. 用 Docker 启动 PostgreSQL `:15432` 和 Redis `:16380`。
2. 在宿主机启动后端 `:8080`。
3. 在宿主机启动前端 `:5173`，将 `/api` 代理到后端。

打开 `http://127.0.0.1:5173`。

```bash
bash scripts/dev.sh status
bash scripts/dev.sh stop
bash scripts/dev.sh docker
```

`Ctrl-C` 会停止当前脚本启动的前后端，开发数据库容器保留。

默认端口被占用时，可以只覆盖冲突的端口。下面的命令同时覆盖后端、前端、数据库和缓存端口：

```bash
DEV_BACKEND_PORT=8081 DEV_WEB_PORT=5174 DEV_PG_PORT=25432 DEV_REDIS_PORT=26380 bash scripts/dev.sh
```

PostgreSQL 和 Redis 仅监听本机。`DEV_PG_USER`、`DEV_PG_PASSWORD`、`DEV_PG_DB` 可用于初始化新的开发数据库卷；更改这些变量不会重建已有数据库的账户或库。

### 手动启动

```bash
docker compose -f docker-compose.dev.yml up -d

cd backend
cp configs/config.example.yaml configs/config.local.yaml
make run

cd ../web
bun install
bun run dev
```

本地私有配置写在 `backend/configs/config.local.yaml`，真实密钥和连接串不要写入示例配置或 Git。

## 运行结构

```mermaid
flowchart LR
  Browser[浏览器] --> Web[web<br/>React + Vite]
  Web -->|/api| Backend[backend<br/>Go + Gin]
  Backend --> PostgreSQL[(PostgreSQL)]
  Backend --> Redis[(Redis)]
  Backend -.未来接入.-> Simulation[交易模拟领域]
```

当前请求链路为：

```text
router → middleware → handler → service → repository / cache
```

模拟业务尚未注册。未来领域应在设计记录确认后接入，核心计算不放在页面、模型或视觉场景中。

## 当前基础能力

- `/health`：只检查进程存活，不访问依赖。
- `/ready`：检查数据库和缓存是否可用。
- 账号、角色、令牌和限流。
- 管理员用户、模型和审计能力。
- 迁移器、Docker 编排、开发和发布脚本。

## 目录结构

```text
Trading-Platform/
├── backend/
│   ├── cmd/                  # server / migrate 入口
│   ├── configs/              # 配置样例和本地覆盖
│   ├── migrations/           # 版本化 SQL
│   └── internal/             # 配置、路由、分层实现和测试
├── web/
│   ├── src/                  # 页面、组件、API、状态和测试
│   └── Dockerfile / nginx.conf
├── docs/
│   ├── design/               # 产品与技术设计记录
│   └── standards/            # 工程规范
├── scripts/                  # 开发、检查、部署、升级和 hooks
├── docker-compose.yml        # 生产编排
└── docker-compose.dev.yml    # 本地数据库和缓存
```

## 新领域的工作顺序

不要直接复制单一商品游戏或创建商品专属引擎。按以下顺序推进：

1. 写训练对象、业务边界和成功指标。
2. 定义商品、合约、企业画像和时间粒度。
3. 定义市场状态、信息可见性和事件模型。
4. 定义动作、限制、结算、失败和回放。
5. 定义风险指标、评分和复盘输出。
6. 定义服务端保存边界与 API。
7. 定义交易工作区信息层级和响应式行为。
8. 先为领域纯函数和转换逻辑写测试，再实现页面。

设计记录放在 `docs/design/<主题>/`，并在 `docs/design/README.md` 建索引。

## 检查

按改动范围执行：

```bash
bash scripts/check.sh web
bash scripts/check.sh backend
```

跨端改动：

```bash
bash scripts/check.sh
```

界面改动：

```bash
node scripts/ui-check.mjs
```

如果连接了开发数据库，可补充迁移冒烟：

```bash
DB_SMOKE=1 bash scripts/check.sh backend
```

## 前端检查

```bash
cd web
bun run format:check
bun run typecheck
bun run lint
bun test
bun run build
```

## 后端检查

```bash
cd backend
make fmt
make lint
make test
```

## 设计与文档

- [平台总体设计](design/平台总体设计/平台总体设计.md)
- [设计记录索引](design/README.md)
- [部署说明](deployment.md)
- [后端规则](../backend/AGENTS.md)
- [前端规则](../web/AGENTS.md)
- [工程规范](standards/README.md)

重要产品、接口、配置、数据库和交互变化都必须同步设计记录和对应 README。开发阶段不修改 `VERSION` 与已发布版本段落，除非任务本身是发版。
