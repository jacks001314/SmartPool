# Syntropy 控制台前端

这是 Syntropy Agent Workspace 的 Web 前端，基于 React 19、TypeScript 与 Vite。公开页面负责产品介绍、安装与模型目录，登录后进入用户控制台和管理员控制台。

## 运行

```bash
cd web
npm install
npm run dev
```

打开终端输出的本地地址。默认从 `/` 进入产品首页，通过右上角登录进入控制台。

```bash
npm run typecheck
npm run build
npm run preview
```

## 已覆盖页面

| 路由 | 页面 | 核心交互 |
| --- | --- | --- |
| `/` | 产品首页 | 产品能力、真实界面预览、模型与下载入口 |
| `/models` | 模型服务 | 当前公开模型目录 |
| `/download` | 下载 | 登录校验、平台推荐、版本校验值与安装包列表 |
| `/guide/install` | 安装指南 | 从安装到首个会话的步骤 |
| `/login` | 登录 | 蓝信、GitHub、Google OAuth、管理员密码备用登录 |
| `/register` | 注册 | 注册后进入验证邮件结果页 |
| `/verify-email` | 邮箱验证 | 重发状态 |
| `/forgot-password` | 找回密码 | 不泄露邮箱是否注册的结果页 |
| `/reset-password` | 重设密码 | 密码一致性校验 |
| `/app/onboarding` | 首次接入 | Provider 验证、默认模型、一次性访问密钥 |
| `/app/overview` | 概览 | 接入摘要、指标、七日趋势、连接状态、最近请求 |
| `/app/connections` | 自有上游（设置 → 高级） | 搜索、状态筛选、批量验证、添加、编辑、验证、停用、删除 |
| `/app/connections/:id` | 连接详情 | 凭据摘要、24 小时用量、模型启停、删除区域 |
| `/app/access-keys` | 访问密钥 | 搜索、状态筛选、创建、一次性密钥展示、详情、撤销 |
| `/app/access-keys/:id` | 密钥详情 | 打开对应密钥的详情抽屉 |
| `/app/usage` | 用量与请求 | 时间范围与模型筛选、趋势图、模型分布、CSV 导出、请求详情 |
| `/app/settings` | 设置 | 账户、外观、通知、密码、会话、数据保留、删除账户 |
| `/admin/users` | 管理员用户 | 搜索、管理员权限、用户状态切换、汇总用量 |
| `/admin/models` | 模型与渠道 | Provider 开关、公共模型启停、价格和限制 |
| `/admin/health` | 系统状态 | 服务状态、延迟、模型流量、Provider 健康 |
| `/admin/audit` | 审计日志 | 搜索、动作筛选、敏感字段说明 |

## 设计系统

- UI 字体：`DM Sans Variable`
- 密钥、模型 ID 与代码：`IBM Plex Mono`
- 图标：Phosphor
- 浅色与深色主题共用语义色变量
- 主操作使用 Syntropy 中性黑色，危险操作使用红色，状态同时显示图标与文字
- 对话框使用原生 `dialog`，保留焦点约束与关闭后焦点返回
- 连续页面内容使用自动布局结构；数据表格在小桌面宽度下保留横向滚动
- 异步操作包含加载、成功、错误、空态与局部刷新反馈

## 原型边界

- 数据和请求均为本地模拟，不连接真实身份服务、Provider 或计费系统。
- 创建访问密钥时生成的值只保存在当前组件状态中，关闭一次性密钥弹窗后无法恢复。
- 完整 Provider Key 不会进入列表、页面状态或浏览器存储；表单只回写脱敏标识。
- 本地仅持久化明暗主题偏好。
- 公开首页、登录与认证流程覆盖桌面和 320px 起的窄屏布局。
- 下载页需要登录；匿名入口会先跳转登录，完成后返回下载页。
- 后端契约与安全边界见 `../docs/model-gateway-backend-design.md`，页面映射与验收标准见 `../docs/model-gateway-product-design.md`。

## 目录

```text
web/
├─ src/
│  ├─ components/    通用控件与图表
│  ├─ pages/         认证、用户控制台、管理员页面
│  ├─ App.tsx        路由、应用外壳、主题和通知
│  ├─ data.ts        仅用于原型的模型、连接、密钥与请求数据
│  ├─ types.ts       前端视图类型
│  └─ styles.css     设计令牌、组件样式与桌面布局
├─ public/
├─ index.html
└─ package.json
```
