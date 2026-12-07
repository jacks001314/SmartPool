# Syntropy 登录即用联动设计

状态：已实现并部署  
日期：2026-12-06  
范围：SmartPool Model Gateway 向 Syntropy Desktop 提供个人模型授权

## 1. 目标与结论

用户在 Syntropy Desktop 中点击一次登录，浏览器完成 GitHub 或 Google 授权后，桌面端自动获得模型目录和可工作的 Provider 配置。用户不填写 Base URL、API Key 或刷新令牌。

SmartPool 同时承担两个职责：

1. 用设备授权、PKCE 和 loopback 回调签发个人网关访问令牌。
2. 用管理员配置的平台渠道提供真实上游模型，并只向用户公开已启用、已定价的平台模型。

生产入口：

- 控制台：`https://console.gbw3bao.com`
- 数据面：`https://api.gbw3bao.com/v1`
- 当前公开模型：`openai/gpt-5.6-sol`

## 2. 授权链路

```mermaid
sequenceDiagram
    participant U as 用户
    participant D as Syntropy 主进程
    participant B as 系统浏览器
    participant C as SmartPool Console
    participant A as SmartPool API
    participant P as 上游 Provider

    U->>D: 点击“登录 Syntropy 模型平台”
    D->>D: 生成 state、PKCE verifier 和 loopback 监听
    D->>C: POST /api/v1/device-authorizations
    C-->>D: authorization_id、authorize_url、expires_in
    D->>B: 打开授权页
    B->>C: 使用现有 GitHub 或 Google 会话
    U->>C: 查看设备与模型并允许
    C-->>B: 302 到 127.0.0.1 回调，携带一次性 code 和 state
    B->>D: GET /oauth/callback
    D->>C: POST /api/v1/oauth/token，携带 code、verifier 和 redirect_uri
    C-->>D: access token、refresh token、网关地址、账户摘要
    D->>D: 用系统安全存储保存凭据并启动本机模型中继
    D->>A: GET /v1/models
    A-->>D: 当前账号可用的平台模型
    D->>D: 写入 Syntropy Provider，完成“登录即用”
```

一次性授权码只出现在 loopback 回调 URL 中。访问令牌与刷新令牌只出现在令牌交换响应和主进程受信存储中。

## 3. SmartPool 授权 API

所有公开端点都受请求体上限、来源校验、限流和审计约束。固定客户端 ID 为 `syntropy-desktop`。

| 方法与路径 | 鉴权 | 作用 |
| --- | --- | --- |
| `POST /api/v1/device-authorizations` | 公开 | 创建 10 分钟有效的设备授权，返回 `authorization_id` 和 `authorize_url` |
| `GET /authorize?authorization_id=...` | Console Session | 展示账户、设备、请求范围与当前平台模型 |
| `GET /api/v1/oauth/authorize/{id}` | Console Session | 读取授权详情 |
| `POST /api/v1/oauth/authorize/{id}/approve` | Session + CSRF | 批准授权并生成 60 秒有效的一次性 code |
| `POST /api/v1/oauth/authorize/{id}/deny` | Session + CSRF | 拒绝授权 |
| `POST /api/v1/oauth/token` | PKCE | 交换访问令牌与刷新令牌 |
| `POST /api/v1/oauth/refresh` | 刷新令牌 | 原子轮换访问令牌与刷新令牌 |
| `POST /api/v1/oauth/revoke` | 刷新令牌 | 撤销设备授权和对应访问密钥 |
| `GET /v1/models` | Bearer | 返回当前授权可用模型 |
| `POST /v1/responses` | Bearer | 非流式或 SSE Responses 请求 |
| `GET /api/v1/account/desktop-grants` | Console Session | 查看用户自己的设备授权 |
| `DELETE /api/v1/account/desktop-grants/{id}` | Session + CSRF | 单独撤销一台设备 |

### 3.1 发起参数

```json
{
  "client_id": "syntropy-desktop",
  "client_version": "0.5.35",
  "device_name": "Windows · workstation",
  "redirect_uri": "http://127.0.0.1:54321/oauth/callback",
  "code_challenge": "base64url-sha256-verifier",
  "code_challenge_method": "S256",
  "state": "base64url-random-32-bytes",
  "requested_scopes": ["models:read", "responses:write"]
}
```

校验规则：

- `client_id` 必须精确等于 `syntropy-desktop`。
- `redirect_uri` 只接受 `localhost`、`127.0.0.1` 或 `[::1]`，必须带显式端口，路径固定为 `/oauth/callback`。
- 回调地址不能包含 userinfo、query 或 fragment。
- `state` 为 43 至 256 个 base64url 或 URL 安全字符。
- `code_challenge` 使用 43 至 128 个 base64url 字符，算法只接受 `S256`。
- 授权请求默认 10 分钟过期，授权码默认 60 秒过期，二者都只能消费一次。

### 3.2 令牌

令牌交换成功返回：

```json
{
  "access_token": "sk_syn_live_***",
  "refresh_token": "srt_***",
  "token_type": "Bearer",
  "expires_in": 900,
  "scope": "models:read responses:write",
  "grant_id": "dg_***",
  "gateway": {
    "base_url": "https://api.gbw3bao.com/v1",
    "wire_api": "responses"
  },
  "account": {
    "user_id": "usr_***",
    "tenant_id": "ten_***",
    "email": "user@example.com"
  }
}
```

默认生命周期由 `.env` 控制：

```dotenv
DESKTOP_AUTH_TTL=10m
DESKTOP_ACCESS_TOKEN_TTL=15m
DESKTOP_REFRESH_TOKEN_TTL=8760h
```

访问令牌是短期 `access_keys` 凭据。刷新时服务端在一个事务内创建新访问密钥、撤销旧访问密钥、替换刷新令牌哈希，并把刷新有效期顺延 365 天。旧刷新令牌立即失效，重复刷新返回 `invalid_grant`。

刷新被禁用、设备授权被撤销、用户或租户停用后，下一次数据面请求返回 `401` 或 `403`。退出登录会撤销当前设备，其他设备的 Grant 保持独立。

### 3.3 数据模型

- `device_authorizations` 保存待批准或已消费的设备授权、PKCE challenge、state、scope 与过期时间。
- `desktop_grants` 保存设备、用户、租户、当前访问密钥和刷新令牌哈希。
- `access_keys.credential_source` 区分手工密钥与平台设备授权，值为 `owned` 或 `platform`。
- `provider_connections.scope` 区分用户自建连接与管理员平台渠道，值为 `user` 或 `platform`。

数据库只保存刷新令牌的 HMAC 哈希。完整访问令牌只在创建或刷新的成功响应中出现一次，之后只保存哈希、前缀和末四位。

## 4. 平台渠道

管理员通过 Console 的“模型与渠道”页维护平台渠道。当前生产渠道为：

- Provider：`openai`
- 显示名称：`HLP GPT-5.6 Sol`
- Base URL：`https://hapi.zgci.info/v1`
- 上游 Key：只保存在服务端加密凭据库

用户设备授权只获得 `credential_source=platform` 且满足以下条件的模型：

- 平台连接启用且健康。
- 模型路由启用。
- 模型定价已配置，`PricingVersion >= 1`。

当前只公开 `openai/gpt-5.6-sol`。管理员在模型页按每百万 token 填写 input、output 和 cached input 价格，保存后同时更新模型路由和可见性。

网关按用户访问密钥限制模型范围，再选择健康的平台渠道。请求记录保存用户、设备、模型、渠道和 token 用量。管理员上游 Key 不进入用户 API、Agent、Renderer、日志或设置导出。

## 5. Syntropy Desktop 接入

### 5.1 Provider 契约

模型页新增第一方模板 `syntropy-account`，显示名称为“Syntropy 模型平台”。选择该模板后：

- 界面不显示 API Key 输入框。
- Base URL 固定为桌面端分配的本机中继地址。
- 模型列表来自 SmartPool `/v1/models`。
- 保存的 Provider 使用 `authMode=syntropy`。
- 默认启用登录后发现的全部平台模型。

桌面端会新增一个托管 Provider，内部模板 ID 为 `syntropy`。它使用 `responses` 协议和 `/models` 目录。

### 5.2 主进程

`SmartPoolAccountManager` 负责完整账号生命周期：

1. 生成 32 字节 `state`、32 字节 PKCE verifier 与 `S256` challenge。
2. 在 loopback 上监听临时回调端口。
3. 发起设备授权并通过系统浏览器打开授权页。
4. 校验回调 state、拒绝重复回调和提前到达的错误。
5. 交换令牌，启动本机模型中继，读取模型目录。
6. 用 Electron `safeStorage` 加密保存访问令牌、刷新令牌和本地中继密钥。
7. 向 Renderer 只返回脱敏登录状态、邮箱、模型目录、本机中继地址和随机中继令牌。

本机中继默认监听 `127.0.0.1:18321`。端口被占用时自动分配到随机空闲端口，并把实际端口写回安全存储。中继只接受随机中继令牌，向上游替换成当前有效的 `sk_syn_live_*` 访问令牌。

每个中继响应带 `Connection: close`。桌面进程重启后会立即复用持久化端口，关闭响应连接可以避免客户端把旧实例的空闲 keep-alive 连接用于新实例。

### 5.3 自动续期

- 请求前检查访问令牌，剩余时间不足 60 秒时先刷新。
- 上游返回 `401` 时强制刷新一次并重试当前请求。
- 并发请求共享同一个刷新 Promise，避免重复使用刷新令牌。
- 首次登录读取模型目录也经过同一刷新逻辑。
- 刷新失败且错误为 `invalid_grant`、过期或撤销时，立即停止中继、清除本地凭据并显示重新登录状态。
- 桌面重启后从 `safeStorage` 恢复账号、模型和本机中继端口，无需再次打开浏览器。

### 5.4 退出

退出顺序固定为：

1. 清除主进程内存中的凭据。
2. 停止本机模型中继。
3. 调用 `/api/v1/oauth/revoke` 撤销远端设备 Grant。
4. 删除 `safeStorage` 加密凭据文件。

远端撤销暂时不可达时，界面保留本地已退出状态并显示警告。旧访问令牌在服务端到期或 Grant 被撤销后失效。

## 6. 安全边界

- GitHub 与 Google Client Secret 只存在于 SmartPool 服务端 `.env`。
- 浏览器 URL 携带一次性 code 和 state，不携带访问令牌或上游 Key。
- PKCE、state 与授权码都只消费一次。
- 回调 host、端口、路径、state 和 redirect_uri 必须完全匹配。
- Renderer 与 DevTools 能看到的只有本机随机中继令牌。
- Master 和 Node 写入 Codex 配置的是本机中继令牌。上游访问令牌与刷新令牌保留在 Desktop 主进程。
- 本机中继令牌至少 32 字节，使用常量时间比较。
- Console 所有写操作校验 Origin 与 CSRF。
- 用户只能查看和撤销自己的设备 Grant。
- 管理员不能读取用户完整访问令牌，用户不能读取平台渠道 Key。
- 日志、审计、错误文本和设置导出不得出现完整 token。

## 7. 验证结果

2026-12-06 生产环境 `syntropy-model-gateway:20261206-ui-v6` 闭环：

| 场景 | 结果 |
| --- | --- |
| 设备授权创建 | `201` |
| 令牌交换 | `200` |
| `/v1/models` | `200`，只返回 `openai/gpt-5.6-sol` |
| 非流式 Responses | `200 completed`，真实 HLP 上游返回 `OK` |
| SSE Responses | `200 text/event-stream`，包含 9 类标准事件 |
| 刷新 | `200`，access token 与 refresh token 均轮换 |
| 刷新后模型目录 | `200` |
| 撤销 | `200` |
| 撤销后旧访问令牌 | `401` |
| 管理员 PATCH 斜杠模型 ID | `200` |
| 桌面主进程生产闭环 | 登录、模型、非流式、SSE、重启后立即请求、退出撤销全部通过 |

自动回归：

- Desktop TypeScript 与 E2E TypeScript 检查通过。
- SmartPool 账号合同测试 5 项通过。
- Provider 与模型设置相关合同/组件测试共 55 项通过。
- Playwright 真实 Electron 窗口验证无 API Key 输入，登录后自动勾选平台模型。
- Go Codex 配置解析测试通过。

生产闭环测试创建的设备 Grant 已全部撤销。失败回归留下的临时 Grant 也已清理。控制台在 1438、898、698 三种宽度完成界面验收，模型搜索、筛选、分页、价格编辑和渠道弹窗均已实际点击验证。

## 8. DSH 参考

DeepSeek Harness 的账号模块提供了可复用的协议模式：

- 一次性授权码、PKCE、固定 loopback 回调和 state 校验。
- 设备信息与作用域在批准前展示。
- 凭据按请求领取，Renderer 不读取完整令牌。
- 退出时先停止本地使用，再撤销远端授权。

SmartPool 在此基础上增加了短期访问令牌、365 天滚动刷新令牌、平台模型目录、本机模型中继和自动 401 重试。

参考源码：

- `D:\qax\reagent\dev\libs\deepseek-harness\packages\account\deepseek-account\src\index.ts:481`
- `D:\qax\reagent\dev\libs\deepseek-harness\packages\account\deepseek-account\src\index.ts:734`
- `D:\qax\reagent\dev\libs\deepseek-harness\packages\account\deepseek-account\src\protocol.ts:83`

## 9. 当前实现入口

- SmartPool 路由：`internal/consoleapi/server.go`
- 设备授权处理器：`internal/consoleapi/desktop_auth_handlers.go`
- 授权、令牌与轮换服务：`internal/desktauth/service.go`
- PostgreSQL Grant 存储：`internal/store/postgres/device_auth.go`
- 数据库迁移：`migrations/0005_device_access.sql`
- Syntropy 账号管理：`desktop_app/apps/desktop/src/main/smartpool-account.ts`
- Syntropy 安全存储：`desktop_app/apps/desktop/src/main/smartpool-credential-store.ts`
- Syntropy 主进程宿主：`desktop_app/apps/desktop/src/main/smartpool-account-host.ts`
- 账号合同测试：`desktop_app/tests/contract/smartpool-account.contract.test.ts`
- 模型设置 E2E：`desktop_app/tests/e2e/smartpool-model-settings.spec.ts`
