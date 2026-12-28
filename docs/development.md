# 开发指南

Trading Platform 当前已完成首期玉米推演工作台、行情适配边界和工作台 Agent 的集成实现。本文说明如何启动本地环境、运行检查和继续扩展领域能力。具体产品方向见 [平台总体设计](design/平台总体设计/平台总体设计.md)。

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
  Backend --> Simulation[预测推演服务]
  Backend --> Market[行情查询服务]
  Backend --> Agent[工作台 Agent]
  Agent --> Market
  Agent --> Simulation
```

当前请求链路为：

```text
router → middleware → handler → service → repository / cache
```

首期推演接口已经实现，接收完整输入并同步返回确定性结果；行情查询和工作台 Agent 复用同一推演服务，Agent 独立试算不会修改当前草稿。

## 当前基础能力

- `/health`：只检查进程存活，不访问依赖。
- `/ready`：检查数据库和缓存是否可用。
- 账号、角色、令牌和限流。
- 管理员用户、模型和审计能力。
- 玉米推演候选生成、情景展开、运行比较、切换点和快照复算。
- 行情查询适配合同、本地固定响应来源和修订价采用；真实商业供应商未配置。
- 工作台 Agent 的上下文、行情查询、提案和独立试算工具链。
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

## 首期推演的实现与验收

1. 玉米案例输入、公式和可手算期望已固化为设计与自动化测试。
2. 确定性计算、多情景比较、候选生成、切换点和同步接口已经实现。
3. `/simulation` 单页工作台已接入行情查询、报价采用、快照复算与工作台 Agent。
4. 行情当前使用本地固定响应适配器；商业行情供应商仍需业务选型后按现有合同接入。
5. 后续规则变化继续先更新设计、可手算样例和边界验收，再修改实现。

设计记录入口见 [设计索引](design/README.md)，首期规则见 [玉米采购与套保推演](design/玉米采购与套保推演/玉米采购与套保推演.md)。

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
