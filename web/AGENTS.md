# AGENTS.md — web

Trading Platform 的 React 前端规则。完整 UI 规则见 `../docs/standards/07-UI与交互.md`。

## 技术栈

- React 19 + TypeScript 严格模式。
- Vite 8，开发时通过 `/api` 代理到后端。
- Tailwind CSS 4 + Base UI 组件体系。
- lucide-react 图标、Motion 动效、Zustand 状态、Axios 请求层。
- Bun test、oxfmt、oxlint。

颜色只来自 `src/index.css` 的 token，动效参数只来自 `src/lib/motion.ts`。

## 当前页面

当前前端只提供平台基础页：

- 平台概览、训练规划与风险框架占位页。
- 运行状态。
- 设计系统（开发时直接访问 `/design`）。
- 登录、账号与密码管理。
- 管理端用户、模型和操作审计。

推演工作台（`/simulation`）实现首期玉米采购与套保推演，设计见 [平台总体设计](../docs/design/平台总体设计/平台总体设计.md)。工作台含参考行情区块，可查询服务端配置的行情来源并把报价写入草稿，价格项保留供应商来源与修订元数据。

## 目录职责

```text
web/
├── src/
│   ├── api/              # 请求函数和前端类型
│   ├── pages/            # 路由页面
│   ├── components/
│   │   ├── ui/           # 基础 UI 组件
│   │   ├── chrome/       # 应用基础视觉件
│   │   └── layout/       # 应用外壳、导航、主题
│   ├── router/           # 路由和懒加载
│   ├── constants/        # 版本等常量
│   ├── lib/              # 工具和动效常量
│   ├── utils/            # 请求、错误、令牌和 SSE 工具
│   ├── stores/           # Zustand 全局状态
│   ├── tests/            # 测试
│   ├── index.css         # token 唯一真源
│   ├── App.tsx           # Provider 组装
│   └── main.tsx          # 挂载入口
├── Dockerfile
├── nginx.conf
└── package.json
```

## 硬性规则

1. 接口调用只放在 `src/api/`，页面和组件不直接 `fetch`。
2. API 层把后端结构转换成前端结构，页面不依赖后端原始字段形状。
3. 请求层统一处理通用错误和未授权事件，页面只处理需要改变本地交互的失败。
4. 类型中不使用 `any` 和 `@ts-ignore`。
5. 组件状态只保留用户真正改变的临时状态，可由 props 推导的值不另存。
6. 文案中的版本、数量和时间从数据读取，不复制另一份真值。
7. 导出函数、类型和字段写清是什么与为什么。
8. 纯函数、转换逻辑和用户可见行为必须有测试。
9. 令牌由请求层统一注入。令牌失效时由 App 清理登录态，页面不自己拼接鉴权或跳转规则。
10. 组件和页面不写颜色字面量，缺 token 时在 `src/index.css` 补齐明暗主题。
11. 动效只引用 `@/lib/motion` 常量，只动 `transform` 和 `opacity`。
12. 数值保持不换行，中文标签不被截断，避免页面级横向滚动。
13. 接口区块具备加载、空、错误三种状态，错误状态提供下一步动作。
14. 关键状态同时使用文字、数值和方向信息，不只依赖颜色或动画。
15. 减弱动效模式下页面仍能完成操作和理解状态。

### 推演工作台

- 按初始状态、情景、候选策略和结果组织操作。价格、数量和日期输入关联清楚的标签、单位及校验反馈。
- 结果显示情景来源、排名、并列和计算失败原因。小屏幕需保留输入到结果的阅读顺序和关键数值，图表需有可访问的数据表达。
- 金额、覆盖数量和排名均使用后端的结构化结果。输入修改后标明当前结果对应上一次运行，重新提交后更新。

## 路由规则

- 路由只负责页面进入，不把模拟状态编码到 URL。
- 需要登录的页面包在 `RequireAuth` 中。
- 管理端页面使用 `RequireRole`。
- 页面数量增加时，使用路由级 `lazy()` 分包。
- 导航、页面标题和可访问名称保持一致。

## 检查

```bash
bun run format:check
bun run typecheck
bun run lint
bun test
bun run build
```

界面改动还要在前端运行后执行：

```bash
node scripts/ui-check.mjs
```

只使用仓库自带的 oxfmt / oxlint，不使用 Prettier 或 ESLint。每次只格式化当前改动文件。
