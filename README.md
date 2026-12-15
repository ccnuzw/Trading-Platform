# Trading Platform

> 交易模拟 / 风险管理训练平台。

Trading Platform 面向采购、套保、库存与风险管理训练。平台不会直接接入真实资金执行交易；后续业务以可复现的模拟场景、确定性交易规则、经营约束和结构化复盘为核心。

当前阶段是**平台初始化期**：先保留通用全栈底座和管理能力，待总体产品、场景体系和交易引擎设计确认后再开始实现具体模拟业务。

## 产品方向

平台计划围绕四个核心环节建设：

1. **学习**：理解现货、期货、基差、套保、库存、现金流和风险管理概念。
2. **模拟**：在固定或可复现的行情场景中完成采购、套保和经营决策。
3. **挑战**：通过趋势、震荡、基差变化、流动性压力和极端事件等场景训练策略稳定性。
4. **复盘**：比较实际策略与基准策略，拆解成本、风险暴露、现金流和决策时点。

首批业务不会直接从旧项目迁入。已经单独验证过的玉米基差交易游戏可作为后续设计参考，但在总体场景模型、交易规则、业务边界和信息架构确认前不接入本仓库。

## 当前保留的基础能力

| 部分 | 当前能力 |
| --- | --- |
| 后端 | Go + Gin；PostgreSQL + Redis；分层架构；版本化迁移；健康检查与就绪探活 |
| 账号 | 注册 / 登录、角色、令牌吊销、登录限流、个人资料与密码管理 |
| 管理 | 用户管理、操作审计、模型供应商与模型目录管理 |
| 前端 | React 19 + Vite + Tailwind CSS 4；响应式应用壳；明暗主题；基础组件与动效约束 |
| 工程 | Docker Compose、开发 / 检查 / 部署脚本、GitHub Actions、格式 / Lint / 测试门禁 |

这些能力属于平台基础设施，不代表未来交易模拟领域模型已经确定。

## 暂未实现的业务能力

当前仓库有意不包含以下业务实现：

- 交易模拟引擎
- 行情生成器
- 商品 / 合约定义
- 场景库
- 企业经营模型
- 库存与现金流模拟
- 采购 / 套保 / 期权等决策工具
- 风险指标与压力测试
- 游戏评分、能力画像和策略 benchmark
- 训练回放与复盘引擎

这些模块会在设计确认后按领域逐步落地，避免把单一玉米案例直接固化成平台架构。

## 技术栈

| 范围 | 技术 |
| --- | --- |
| Web | React 19、TypeScript、Vite 8、Tailwind CSS 4、Base UI、Motion、Zustand |
| Backend | Go 1.26、Gin、GORM、PostgreSQL 16、Redis |
| Tooling | Bun、oxfmt、oxlint、golangci-lint、Docker Compose |

## 命名约定

| 位置 | 值 |
| --- | --- |
| 产品名 | `Trading Platform` |
| 仓库名 | `Trading-Platform` |
| Go module | `github.com/ccnuzw/trading-platform` |
| Web 包名 | `@trading-platform/web` |
| 默认数据库 | `trading_platform` |
| Docker 镜像 | `trading-platform-backend`、`trading-platform-web` |
| JWT issuer | `trading-platform` |

## 快速开始

开发环境：

```bash
bash scripts/dev.sh
```

默认入口：

- Web：`http://127.0.0.1:5173`
- Backend：`http://127.0.0.1:8080`
- PostgreSQL：`127.0.0.1:15432`
- Redis：`127.0.0.1:16380`

更完整的环境、目录和配置说明见 [docs/development.md](docs/development.md)。

## 检查

按改动范围运行：

```bash
bash scripts/check.sh web
bash scripts/check.sh backend
```

跨前后端改动可直接运行：

```bash
bash scripts/check.sh
```

界面改动还需要执行：

```bash
node scripts/ui-check.mjs
```

## 设计文档

- [平台总体设计](docs/design/平台总体设计/平台总体设计.md)：当前产品边界、领域方向和实施原则。
- [设计记录索引](docs/design/README.md)：后续所有重要设计决策的入口。
- [开发说明](docs/development.md)：环境、目录、检查和常用任务。
- [部署说明](docs/deployment.md)：生产部署、升级、备份与回退。
- [代码与工程规范](docs/standards/README.md)：全仓可检查规则。

## 开发原则

- **模拟规则优先确定性**：行情、交易、结算和评分必须可测试、可回放、可解释。
- **计算与解释分离**：未来即使接入模型，核心价格、头寸、盈亏、风险和评分仍由确定性代码计算；模型只承担受控的解释或教学辅助。
- **场景配置优先于复制代码**：商品、企业、行情、事件和训练目标尽量数据化，不为每个品种复制一套引擎。
- **真实交易隔离**：当前产品是模拟与训练平台，不配置实盘下单、资金托管或自动交易能力。
- **先设计后扩展**：新业务域先形成设计记录，再新增数据表、接口和页面。

## 仓库状态

这是一个新的独立仓库初始化版本。当前重点是建立干净、可扩展的交易模拟平台底座；具体场景和交易玩法将在后续设计阶段逐步加入。

## 许可

原创代码按 [Apache License 2.0](LICENSE) 发布；第三方组件、依赖和素材的许可见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
