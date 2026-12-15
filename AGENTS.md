# AGENTS.md — Trading Platform 仓库入口

本文件写给在本仓库工作的 AI 编码助手和开发者。当前产品定位为**交易模拟 / 风险管理训练平台**。

仓库处于平台初始化阶段：通用全栈能力已经保留；具体交易模拟、行情生成、场景体系和评分复盘能力需要在总体设计确认后再实现。

## 优先级

冲突时按以下顺序处理：

1. 用户当前请求与已经确认的产品行为。
2. 目标目录最近的 `AGENTS.md`。
3. 本文件。
4. `docs/standards/` 与 `docs/design/` 中已经确认的设计记录。

## 当前产品边界

Trading Platform 用于交易、采购、套保、库存、现金流和风险管理的模拟训练。

当前明确的边界：

- 不接真实资金，不执行实盘下单。
- 不把某一个商品或某一套教学场景固化成平台架构。
- 商品、企业、行情、事件、规则和训练目标优先设计成可配置能力。
- 行情、交易、结算、风险指标和评分优先采用确定性代码，保证可测试、可回放、可解释。
- 模型能力可以用于教学解释、场景辅助和复盘表达，但不能替代核心财务与交易计算。
- 具体模拟业务在设计确认前不提前实现。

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

### 先设计业务域

新增以下任一能力前必须先写设计记录：

- 商品与合约模型
- 行情生成器
- 场景引擎
- 采购 / 套保 / 交易规则
- 库存与现金流模型
- 风险指标
- 压力测试
- 评分、能力画像与 benchmark
- 回放与复盘
- AI 教练或模型参与的训练流程

设计记录放在 `docs/design/<主题>/`，至少明确：业务边界、状态模型、数据合同、确定性要求、失败条件、测试方法和扩展边界。

### 业务规则必须可复现

交易模拟领域后续实现时遵守：

- 金额、数量和价格单位必须明确。
- 核心规则不能读取当前时间、DOM 或不可控随机源。
- 需要随机性的场景必须保存种子或事件序列。
- 同一初始状态 + 同一行动日志必须能重放得到同一结果。
- UI 不重复实现价格、盈亏、风险或评分公式。
- 回放文件不能把最终分数当成真源，必须可重新计算。

### 不为商品复制引擎

未来支持玉米、豆粕、大豆、油脂、棉花等商品时，优先抽象：

- commodity definition
- contract definition
- scenario definition
- enterprise profile
- market regime
- event deck
- simulation rules

禁止简单复制 `corn-engine`、`soy-engine`、`cotton-engine` 等平行实现。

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

设计索引见 [docs/design/README.md](docs/design/README.md)。当前总体产品方向见 [平台总体设计](docs/design/平台总体设计/平台总体设计.md)。

在总体设计进一步确认前，不把此前独立实现的玉米基差游戏直接迁入本仓库；它只作为验证过的原型与设计参考。

## 交付报告

完成代码或初始化任务时必须说明：

1. **改了什么**：关键文件和行为。
2. **验证了什么**：实际执行的命令和结果。
3. **当前状态**：未提交 / 已提交未推送 / 已部署等。

未执行的验证不能写成已经通过。
