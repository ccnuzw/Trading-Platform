# Trading Platform

> 面向贸易与风险决策的预测推演与策略比较模拟器。

用户输入当前状态、未来情景和备选动作，系统推演每种组合的结果，并在各情景下找出有效候选中预计毛利最高的方案。首期用一笔玉米基差销售来比较采购节奏和空头套保。未来价格来自示例、人工假设或服务端配置的行情来源。

当前仓库已实现首期玉米推演工作台与接口、行情适配合同 / 本地固定响应适配器，以及工作台 Agent 四项服务端工具与独立试算交互；集成验收已覆盖手算样例、行情修订采用形成新快照、Agent 行情引用 → 提案 → 独立试算链路、引用边界、超时 / 预算、结果对账和 `/simulation` 响应式 UI；真实商业行情供应商待业务选定。

## 当前保留的基础能力

| 部分 | 当前能力 |
| --- | --- |
| 后端 | Go + Gin；PostgreSQL + Redis；分层架构；版本化迁移；健康检查与就绪探活 |
| 账号 | 注册 / 登录、角色、令牌吊销、登录限流、个人资料与密码管理 |
| 管理 | 用户管理、操作审计、模型供应商与模型目录管理 |
| 前端 | React 19 + Vite + Tailwind CSS 4；响应式应用壳；明暗主题；基础组件与动效约束 |
| 工程 | Docker Compose、开发 / 检查 / 部署脚本、GitHub Actions、格式 / Lint / 测试门禁 |

## 首期计划

- 一个推演工作台，支持载入示例、编辑状态与未来假设，按采购日期、批次和套保档位生成候选。
- 同步返回各情景的方案排名、预计毛利拆解、与当前计划的差额及跨情景毛利范围，支持比较两个方案的切换价格。
- 首期范围为单笔玉米基差销售、一个期货合约和人工情景。系统输出推演结果，实盘执行在产品范围之外。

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

- 首期范围、接口、玉米计算规则及后续接入计划汇总在 [设计索引](docs/design/README.md)。
- 环境、目录、检查和常用任务见 [开发说明](docs/development.md)。
- 生产部署、升级、备份与回退见 [部署说明](docs/deployment.md)。
- 全仓可检查规则见 [代码与工程规范](docs/standards/README.md)。

## 开发原则

- 后端负责确定性计算，同一输入和规则版本能重算出相同结果。
- 来源明确的未来假设进入情景输入，工作台展示结构化计算结果。
- 先完成可手算、可验证的案例，再按需要扩展公共规则。

## 许可

原创代码按 [Apache License 2.0](LICENSE) 发布；第三方组件、依赖和素材的许可见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
