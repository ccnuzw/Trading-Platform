# AGENTS.md — Trading Platform 仓库入口

本文件写给在本仓库工作的 AI 编码助手和开发者。当前产品定位为**预测推演与策略比较模拟器**，用于贸易与风险决策。

仓库已具备通用全栈底座，当前重点为首期玉米推演设计。

## 优先级

冲突时按以下顺序处理：

1. 用户当前请求与已经确认的产品行为。
2. 目标目录最近的 `AGENTS.md`。
3. 本文件。
4. `docs/standards/` 与 [设计索引](docs/design/README.md) 中适用于当前任务的已确认设计。

## 当前产品边界

- 首期围绕一个工作台，输入初始状态、未来情景和候选策略，输出各情景的预计毛利、排序和方案比较。
- 以单笔玉米基差销售为第一个案例。订单条款、已采购数量、成本和行情作为推演输入快照。
- 首期使用示例与人工情景。自动行情预测、正式业务台账和组合优化在首期范围之外。
- 实盘账户、资金托管和真实交易执行在产品范围之外。

## 当前保留能力

### Backend

- Go + Gin 分层 HTTP 服务。
- PostgreSQL + Redis。
- 自研版本化数据库迁移器。
- 用户注册、登录、资料、密码与角色管理。
- JWT、登录限流和令牌吊销。
- 模型供应商和模型目录管理。
- 操作审计。
- `/health` 与 `/ready`。

### Web

- React 19 + TypeScript + Vite。
- Tailwind CSS 4 + Base UI 组件体系。
- 应用壳、响应式导航、明暗主题。
- 登录、账号、用户管理、模型管理、审计和运行状态页面。
- Motion、Zustand、Axios 请求层。

### Engineering

- Docker Compose。
- 本地开发、检查、部署与升级脚本。
- oxfmt / oxlint / golangci-lint。
- GitHub Actions 与提交前检查。

这些都是基础能力，不代表未来的交易领域模型已经确定。

## 仓库结构

```text
Trading-Platform/
├── backend/                # Go 后端
├── web/                    # React 前端
├── docs/
│   ├── design/             # 产品与技术设计记录
│   └── standards/          # 可检查的工程规范
├── scripts/                # 开发、检查、部署与维护脚本
├── docker-compose.yml
├── docker-compose.dev.yml
├── README.md
└── AGENTS.md
```

## 开发原则

### 先设计推演案例

新增或变更推演规则前，先在 `docs/design/` 的相关主题明确业务边界、输入和输出、价格与数量单位、失败条件以及可手算的验收样例。商品差异优先通过明确输入和规则表达，出现具体复用需求时再抽取公共能力。

### 推演必须可复现

- 核心计算只读取显式输入和规则版本，网络、系统当前时间、DOM 和随机源留在计算边界外。
- 情景须标记来源，推演结果可以用相同输入和规则版本重新计算。
- 盈亏、套保手数与排名由后端计算。页面和模型应用消费结构化结果。

## 后端约束

详细规则见 [backend/AGENTS.md](backend/AGENTS.md)。核心链路：

```text
router → middleware → handler → service → repository / cache → PostgreSQL / Redis
```

- 依赖单向下行。
- 依赖只在 `backend/internal/initialize/app.go` 组装。
- HTTP 响应只走 `internal/pkg/response`。
- 业务错误使用 `internal/pkg/errcode`。
- 用户数据必须按用户隔离。
- 新业务域按域建立子包，不再往技术层根目录堆业务文件。
- 数据库结构只通过 `backend/migrations/` 向前演进。

## 前端约束

详细规则见 [web/AGENTS.md](web/AGENTS.md)。

- 接口调用只放 `web/src/api/`。
- 页面不直接处理后端原始响应。
- 颜色只来自 `web/src/index.css` token。
- 动效参数只来自 `web/src/lib/motion.ts`。
- 输入必须有可访问标签。
- 错误、空状态、加载状态必须有明确用户反馈。
- 不依赖颜色或动画传递关键交易状态。
- 数据密集型交易页面必须避免页面级横向滚动。

## 工作方式

- 先读目标文件和相邻实现，再编辑。
- 行为变化和重构必须有对应测试。
- 不回退用户或其他工作的未提交改动。
- 不顺手格式化无关文件。
- 不写入密钥、令牌、真实连接串和运行时数据。
- 用户可见行为、配置、接口或产品边界变化时同步更新文档。
- 不创建没有明确检查办法的“必须”规则。

## Git 与副作用边界

用户说“改”只授权改文件和验证，不自动授权提交、推送、开 PR、部署或发版。

| 用户要求 | 允许动作 |
| --- | --- |
| 看 / 分析 | 只读 |
| 改 / 初始化 / 优化 | 改文件 + 相关检查 |
| commit | 本地提交 |
| push / PR | 推送并按要求创建 PR |
| 部署 / 上线 | 构建并部署 |
| 发版 | 更新版本、标签与 Release |

当前仓库初始化时可以创建新的 `.git`，但除非用户明确要求，不创建 commit、不配置远程、不 push。

## 格式与检查

前端：

```bash
cd web
bun run format:check
bun run typecheck
bun run lint
bun test
bun run build
```

后端：

```bash
cd backend
make fmt
make lint
make test
```

也可以在根目录按影响范围执行：

```bash
bash scripts/check.sh web
bash scripts/check.sh backend
```

界面变化还要运行：

```bash
node scripts/ui-check.mjs
```

前端只使用仓库自己的 oxfmt / oxlint，不使用 Prettier / ESLint。Go 格式化使用仓库配置的 golangci-lint formatter。

## 设计记录

首期的产品范围、接口契约和计算规则见 [设计索引的当前设计基线](docs/design/README.md#当前设计基线)。历史访谈和旧方案供追溯背景，第三方数据与 Agent 设计用于相应接入阶段。

## 交付报告

完成代码或初始化任务时必须说明：

1. **改了什么**：关键文件和行为。
2. **验证了什么**：实际执行的命令和结果。
3. **当前状态**：未提交 / 已提交未推送 / 已部署等。

未执行的验证不能写成已经通过。
