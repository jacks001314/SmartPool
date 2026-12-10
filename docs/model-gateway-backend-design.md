# 模型授权网关后端架构、数据模型与 API

- 状态：Draft v0.1
- 日期：2026-12-06
- 关联文档：[产品与前端设计](model-gateway-product-design.md)
- 工作名：Syntropy Model Gateway
- 公网入口：控制台与模型数据面分离

## 1. 架构结论

### 1.1 目标形态

```mermaid
flowchart LR
  Browser[用户浏览器] --> CDN[CDN / 静态前端]
  CDN --> ConsoleAPI[console-api]
  Client[Codex / SDK / Agent] --> ModelGateway[model-gateway]
  ConsoleAPI --> PostgreSQL[(PostgreSQL)]
  ConsoleAPI --> Redis[(Redis)]
  ModelGateway --> PostgreSQL
  ModelGateway --> Redis
  ModelGateway --> Engine[Bifrost Core Provider Engine]
  Engine --> OpenAI[OpenAI API]
  Engine --> DeepSeek[DeepSeek API]
  Engine --> More[后续 Provider]
```

- `console-api` 是公开控制面，只处理登录、连接、访问密钥、用量和管理。
- `model-gateway` 是公开数据面，只处理 `/v1/models`、`/v1/responses` 等模型调用。
- 两个服务来自同一个 Go 代码库，独立构建、部署和扩容。
- `model-gateway` 是唯一接触用户 Provider Key 和上游 Provider 的在线服务。
- Bifrost Core 作为进程内 Provider Engine，不直接暴露 HTTP 管理端或 Dashboard。
- 权威用户、凭据、权限、额度和用量都保存在本产品自己的 PostgreSQL 与 Redis 中。

### 1.2 为什么进程内使用 Bifrost Core

Bifrost Core 提供 Provider 调用和协议转换，Bifrost OSS 的多节点运行时状态不进入关键链路。

- 网关可以按无状态服务水平扩容。
- 用户凭据只来自本产品加密凭据库，不复制到独立 Bifrost 数据库。
- 预算和限流由本产品统一执行，避免多个 Bifrost 实例各自计数。
- 公网只暴露本产品自己的 `/v1` 接口，不暴露 Bifrost 管理面和运行状态。
- Provider Engine 被封装成内部接口，后续可以替换实现而不修改 HTTP 契约。

### 1.3 首版 Provider Engine 契约

```go
type ProviderEngine interface {
    ListModels(context.Context, EngineCredential, ListModelsInput) ([]ModelDescriptor, error)
    Responses(context.Context, EngineCredential, ResponsesInput) (ResponsesResult, error)
    ResponsesStream(context.Context, EngineCredential, ResponsesInput) (StreamResult, error)
}
```

`EngineCredential` 至少包含 Provider、明文 Key、Base URL、上游模型 ID 和网络配置。该对象只在当前请求栈存在，不进入日志、metrics、trace attributes 或错误响应。

Bifrost Core 适配器使用请求级 Direct Key 上下文传入凭据，并在我们的代码中执行模型白名单、预算和审计。Bifrost 自带的虚拟 Key 与预算插件不用于权威授权。

实现前必须完成一个专项 spike，验证当前固定版本的 Bifrost Core 满足：

- 可以直接使用请求级 Key 调用 `Responses` 与 `ResponsesStream`。
- 不要求把用户 Key 注册进全局 Provider Key 池。
- OpenAI 与 DeepSeek 的 Responses 转换、工具调用和流式事件满足 Codex 契约。
- 上游 401、429、5xx、取消和超时可以分类。
- 流结束后能够获得可结算的 usage。

若上述任一条件不满足，Provider Engine 仍保留同一接口，首版可以临时接内部 Bifrost HTTP 服务，但不能把该临时结构当成最终公网架构。

## 2. 代码库结构

建议仓库结构：

```text
cmd/
  console-api/
  model-gateway/
  worker/
internal/
  auth/
  config/
  credentials/
  consoleapi/
  gateway/
  gatewayhttp/
  identity/
  modelcatalog/
  policy/
  providerengine/
  providerengine/bifrost/
  quota/
  storage/
  storage/postgres/
  usage/
  admin/
  obs/
  mail/
api/
  openapi/
    model-gateway.v1.yaml
web/
  console/
migrations/
docs/
```

职责：

| 包 | 职责 |
| --- | --- |
| `auth` | OAuth 身份、密码备用登录、session、CSRF、可选邮件验证与恢复 |
| `credentials` | 凭据加密、解密、轮换和 AAD |
| `identity` | 用户、空间、成员关系和管理员角色 |
| `modelcatalog` | Provider 模板、公共模型 ID、能力与价格 |
| `policy` | 用户状态、连接状态、模型范围和访问密钥范围 |
| `quota` | Redis 限额、并发和预算预留 |
| `gateway` | 统一请求流程和 Provider Engine 调用 |
| `gatewayhttp` | OpenAI 兼容 HTTP、SSE、错误映射和取消 |
| `usage` | 请求记录、Token 结算和日聚合 |
| `consoleapi` | 控制台 JSON API |
| `admin` | 管理员操作与审计 |
| `storage` | 数据访问接口和事务边界 |
| `obs` | 日志、指标、追踪和敏感字段过滤 |

`docs/openapi-model-gateway.v1.yaml` 是控制面 HTTP 契约的唯一事实源。Go 类型和前端客户端从该文件生成，或由契约测试保证命名一致。

## 3. 身份与授权

### 3.1 用户与空间

首版开放个人空间，但数据表从开始就保留空间边界。

- GitHub / Google 首次登录后自动创建用户与一个 `personal` 空间。
- 外部身份以 `(provider, subject)` 唯一，同一 Provider 对同一用户最多绑定一次。
- 所有模型连接、访问密钥、用量和预算都带 `tenant_id`。
- 个人用户是空间唯一成员和 Owner。
- 管理员是平台级角色，不自动加入用户空间。
- 团队空间属于后续能力，不需要重写核心表。

### 3.2 控制台会话

- 主登录方式是 GitHub 或 Google OAuth，Provider 必须返回已验证邮箱。
- OAuth 自动建号直接将邮箱标记为已验证，不发送验证邮件。
- 管理员或已有密码账号可使用邮箱密码作为备用入口。
- 密码使用 Argon2id 哈希。
- 登录成功后生成至少 256-bit 随机 session token。
- 浏览器保存 HttpOnly、Secure、SameSite=Lax Cookie。
- 数据库中只保存 session token 的 HMAC。
- 修改密码、重置密码和敏感操作后撤销其他 session。
- 所有修改请求校验 CSRF Token。
- 管理员账户后续增加 TOTP 要求。

### 3.3 模型访问密钥

格式：

```text
sk_syn_live_<random>
```

- 使用 32 字节加密安全随机数。
- 完整密钥只在创建响应中返回一次。
- 数据库保存 `key_prefix`、`key_hash` 和 `last4`。
- `key_hash` 使用服务端查找密钥 HMAC-SHA-256。
- 鉴权时使用前缀缩小查询范围，再做常量时间比较。
- 密钥可设模型范围、预算、RPM、并发、过期时间。
- 撤销后立即写入 Redis 失效缓存，并拒绝后续请求。
- 若 Redis 不可用，鉴权回退到 PostgreSQL 并采用 fail-closed 策略。

### 3.4 管理员权限

管理员角色：

- `platform_admin`：用户、模型、渠道、审计。
- `platform_support`：只读用户与请求元数据。
- `platform_operator`：渠道健康与配置，不管理用户身份。

管理员 API 永不返回完整 Provider Key。可以查看认证类型、末四位、更新时间、状态和最近验证结果。

## 4. 数据模型

默认使用 PostgreSQL。主键使用 UUIDv7。所有时间使用 UTC。

### 4.1 users

| 字段 | 类型 | 约束 |
| --- | --- | --- |
| `id` | uuid | PK |
| `email` | text | normalized lowercase, unique |
| `display_name` | text | 1..100 |
| `password_hash` | text | Argon2id |
| `email_verified_at` | timestamptz | nullable |
| `status` | text | pending, active, suspended, deleted |
| `last_login_at` | timestamptz | nullable |
| `created_at` | timestamptz | not null |
| `updated_at` | timestamptz | not null |

### 4.2 tenants

| 字段 | 类型 | 约束 |
| --- | --- | --- |
| `id` | uuid | PK |
| `kind` | text | personal, team |
| `name` | text | not null |
| `status` | text | active, suspended, deleted |
| `created_at` | timestamptz | not null |
| `updated_at` | timestamptz | not null |

### 4.3 tenant_members

| 字段 | 类型 | 约束 |
| --- | --- | --- |
| `tenant_id` | uuid | FK tenants |
| `user_id` | uuid | FK users |
| `role` | text | owner, admin, member |
| `created_at` | timestamptz | not null |

主键为 `(tenant_id, user_id)`。首版每个用户只自动创建一个 personal tenant。

### 4.4 login_sessions

| 字段 | 类型 | 约束 |
| --- | --- | --- |
| `id` | uuid | PK |
| `user_id` | uuid | FK users |
| `token_hash` | bytea | unique |
| `csrf_secret` | bytea | encrypted or HMAC |
| `ip_hash` | bytea | nullable |
| `user_agent` | text | truncated |
| `expires_at` | timestamptz | not null |
| `revoked_at` | timestamptz | nullable |
| `created_at` | timestamptz | not null |

### 4.5 provider_connections

| 字段 | 类型 | 约束 |
| --- | --- | --- |
| `id` | uuid | PK |
| `tenant_id` | uuid | FK tenants |
| `user_id` | uuid | FK users |
| `provider` | text | openai, deepseek |
| `label` | text | 1..100 |
| `auth_kind` | text | api_key |
| `base_url` | text | canonical HTTPS URL |
| `encrypted_secret` | bytea | KMS/AES-GCM ciphertext |
| `encryption_key_version` | int | not null |
| `secret_prefix` | text | 脱敏前缀 |
| `secret_last4` | text | 4 chars |
| `status` | text | verifying, active, needs_attention, disabled |
| `last_verified_at` | timestamptz | nullable |
| `last_error_class` | text | nullable, sanitized |
| `enabled` | boolean | not null |
| `routing_priority` | integer | 0..1000，越大越优先 |
| `routing_weight` | integer | 1..100，同级按权重分流 |
| `created_at` | timestamptz | not null |
| `updated_at` | timestamptz | not null |

连接规则：

- 同一租户可创建多条同 Provider 连接，每条连接使用独立的 Base URL、API Key 和上游模型目录。
- 连接验证会读取上游模型列表并写入 `connection_models`。请求按上游模型 ID 选择能提供该模型的连接。
- Provider 字段当前表示协议适配器（`openai`、`deepseek`）。显示名称用于区分 OpenAI、OpenRouter、Groq、qax 等兼容服务。
- 同一上游模型存在多条可用连接时，先确定能精确提供该模型的候选集合，再选择最高优先级分组，并在该分组内按 `routing_weight` 加权随机。未写入模型目录的历史连接只作为兼容候选。
- 首个渠道返回上游认证失败、模型不存在、限流或 5xx 等可切换错误时，网关按优先级继续尝试候选连接，单次请求最多 3 个。400/422 等客户端请求错误直接返回，不重放；SSE 已开始输出后也不会中途重放。请求日志记录最终使用的连接。

### 4.6 connection_models

| 字段 | 类型 | 约束 |
| --- | --- | --- |
| `connection_id` | text | FK provider_connections |
| `upstream_model_id` | text | 上游模型目录返回的真实模型名 |
| `discovered_at` | timestamptz | not null |

主键为 `(connection_id, upstream_model_id)`。用户侧公共模型 ID 由 `provider/upstream_model_id` 生成，已建档模型会使用价格、上下文和能力元数据，未建档模型仍可直接调用。

Bifrost 的模型目录会统一返回 `provider/model` 形式。网关在写入 `connection_models` 前只移除一层 Provider 前缀，保存上游真实模型名；对外再生成一层公共 Provider 前缀。因此公开 ID 始终只有一个协议前缀，例如 `openai/gpt-5.1`，而带斜杠的上游模型名（例如 `anthropic/claude-sonnet-4`）仍会完整保留。`0004_normalize_discovered_model_ids.sql` 会把旧版本已写入的双重前缀连接模型和访问密钥白名单归一化。

### 4.7 access_keys

| 字段 | 类型 | 约束 |
| --- | --- | --- |
| `id` | uuid | PK |
| `tenant_id` | uuid | FK tenants |
| `user_id` | uuid | FK users |
| `name` | text | 1..100 |
| `key_prefix` | text | indexed |
| `key_hash` | bytea | unique |
| `secret_last4` | text | 4 chars |
| `allowed_models` | jsonb | public model allowlist |
| `monthly_budget_micros` | bigint | nullable, >= 0 |
| `rpm_limit` | int | nullable |
| `concurrency_limit` | int | nullable |
| `expires_at` | timestamptz | nullable |
| `last_used_at` | timestamptz | nullable |
| `revoked_at` | timestamptz | nullable |
| `created_at` | timestamptz | not null |
| `updated_at` | timestamptz | not null |

费用使用整数 micro-USD 保存，避免浮点误差。

### 4.8 model_routes

公共模型由平台维护，用户可以只为已连接 Provider 的模型创建访问密钥。

| 字段 | 类型 | 约束 |
| --- | --- | --- |
| `public_model_id` | text | PK |
| `provider` | text | not null |
| `upstream_model_id` | text | not null |
| `display_name` | text | not null |
| `enabled` | boolean | not null |
| `capabilities_json` | jsonb | context, tools, image, reasoning |
| `pricing_version` | int | not null |
| `created_at` | timestamptz | not null |
| `updated_at` | timestamptz | not null |

首版公共模型 ID 使用 `provider/model` 形式，例如 `openai/gpt-5.6` 和 `deepseek/deepseek-chat`。

### 4.9 pricing

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `version` | int | 价格表版本 |
| `public_model_id` | text | 模型 |
| `input_per_million_micros` | bigint | 输入价格 |
| `output_per_million_micros` | bigint | 输出价格 |
| `cached_input_per_million_micros` | bigint | nullable |
| `valid_from` | timestamptz | 生效时间 |
| `valid_to` | timestamptz | nullable |

价格表用于预算和展示费用。BYO 模式下它是用户侧估算，不代表平台实际扣费。

### 4.10 request_events

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `request_id` | text | PK，幂等键 |
| `tenant_id` | uuid | 路由维度 |
| `user_id` | uuid | 路由维度 |
| `access_key_id` | uuid | 路由维度 |
| `connection_id` | uuid | 路由维度 |
| `provider` | text | not null |
| `public_model_id` | text | not null |
| `upstream_model_id` | text | not null |
| `started_at` | timestamptz | not null |
| `completed_at` | timestamptz | nullable |
| `status_code` | int | nullable |
| `error_class` | text | nullable |
| `input_tokens` | bigint | default 0 |
| `cached_input_tokens` | bigint | default 0 |
| `output_tokens` | bigint | default 0 |
| `cost_micros` | bigint | default 0 |
| `first_token_ms` | int | nullable |
| `duration_ms` | int | nullable |
| `client_ip_hash` | bytea | nullable |

默认不保存 prompt、response 正文、完整 headers 或 Provider Key。

### 4.11 usage_daily

按 `(day_utc, tenant_id, user_id, access_key_id, public_model_id)` 聚合请求数、Token、费用、成功数和错误分类。由异步 worker 从 `request_events` 汇总，并支持重算。

### 4.12 admin_audit_logs

记录管理员 ID、动作、目标类型、目标 ID、变更前后非敏感摘要、请求 ID、时间。凭据只记录“已创建”“已轮换”“已撤销”，不记录值。

### 4.13 feedback

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | text | PK |
| `tenant_id` | text | 提交时所在租户 |
| `user_id` | text | 提交用户 |
| `category` | text | bug, feature, experience, other |
| `message` | text | 10..4000 个 Unicode 字符 |
| `page_url` | text | 最多 500 个字符的页面路径 |
| `status` | text | open, in_progress, resolved |
| `admin_note` | text | 管理员备注，最多 2000 个字符 |
| `created_at` | timestamptz | 提交时间 |
| `updated_at` | timestamptz | 最近处理时间 |
| `resolved_at` | timestamptz | 最近一次标记已解决的时间 |

`delivery_status`、`external_issue_number`、`external_issue_url` 和 `delivery_error` 保存 GitHub Issue 投递结果。反馈正文按纯文本保存和渲染。管理员列表通过用户与租户关联补全邮箱和显示名。用户用量由 `request_events` 最近 30 天按 `user_id` 聚合，不另建重复账本。

### 4.14 syntropy_feedback_events

保存 Syntropy Master 通过 `POST /v1/feedback` 上传的已归一化运行时事件。`report_id` 是幂等键；租户、用户、访问密钥、事件来源、严重级别、错误码、消息、调用栈、关联 ID、版本、平台、技术属性、Master 信息和接收时间分别落列。`occurred_at` 来自发送方的 `occurred_at_ms`，`received_at` 由网关认证通过后生成。该表与 `feedback` 分离，因为前者是运行时遥测事件，后者是控制台提交并投递到 GitHub 的问题记录。

### 4.15 其他表

- `email_verification_tokens`
- `password_reset_tokens`
- `user_platform_roles`
- `provider_health_snapshots`
- `outbox_jobs`

所有一次性 token 只保存哈希，使用后立即失效，并有短有效期。

## 5. 凭据安全

### 5.1 加密

- Provider Key 使用 AES-256-GCM。
- 生产环境使用 KMS 管理 KEK，数据库保存带版本号的数据密钥密文。
- AAD 至少包含 `tenant_id`、`connection_id`、`provider` 和密钥版本。
- 解密只在模型请求或连接验证时发生。
- 明文只存在于内存中的短生命周期对象。
- 自动清除策略包括不复制到全局变量、不进入 channel 列表以外的长期缓存。
- 日志、trace、panic、metrics 和前端响应统一经过敏感字段过滤。

### 5.2 轮换与撤销

轮换 Provider Key：

1. 验证新 Key。
2. 开启数据库事务写入新 ciphertext 和新版本。
3. 更新状态。
4. 让 Redis 凭据缓存失效。
5. 记录非敏感审计事件。

撤销连接：

1. 标记连接为 disabled。
2. 使凭据缓存和访问密钥授权缓存失效。
3. 停止新请求。
4. 对仍在运行且已持有该连接的请求发送取消。
5. 按保留策略删除密文。

### 5.3 管理员不可见

所有存储读接口默认返回 `ProviderConnectionSummary`，其中没有 `encrypted_secret` 或明文 Key。只有模型请求使用的专用 CredentialReader 能读取密文并解密。

## 6. 请求处理

### 6.1 Responses 处理流程

```mermaid
sequenceDiagram
  participant C as Codex/SDK
  participant G as model-gateway
  participant R as Redis
  participant DB as PostgreSQL
  participant B as Bifrost Core
  participant P as Provider

  C->>G: POST /v1/responses
  G->>G: 解析 sk_syn 并计算 HMAC
  G->>DB: 查询访问密钥与授权摘要
  G->>R: 检查撤销缓存
  G->>G: 校验用户、模型、过期、预算、RPM、并发
  G->>R: 原子预留请求与估算 Token
  G->>DB: 读取连接元数据
  G->>DB: 读取并解密 Provider Key
  G->>B: Responses / ResponsesStream
  B->>P: Provider 请求
  P-->>B: SSE 或 JSON
  B-->>G: 标准化事件与 usage
  G-->>C: 原协议 SSE 或 JSON
  G->>R: 结算预算并释放并发
  G->>DB: 异步写 request_event
```

### 6.2 授权顺序

必须按以下顺序 fail-closed：

1. API Key 格式与前缀合法。
2. 访问密钥存在且未撤销。
3. 访问密钥未过期。
4. 用户与空间状态正常。
5. 请求模型在访问密钥允许范围内。
6. 模型在平台启用。
7. 用户有该 Provider 的正常连接。
8. 上游模型在连接中启用。
9. 月预算未耗尽。
10. RPM 与并发未超限。
11. 凭据可解密且可用。

任何一步失败都不得联系上游 Provider。

### 6.3 金额与预算

- Provider Key 归属用户，上游费用由用户自行承担。
- 网关预算用于限制允许产生的估算上游费用。
- 计算时使用整数 micro-USD。
- 请求开始按输入 Token 估算与 `max_output_tokens` 预留。
- 流正常结束后按 Provider usage 结算。
- 流中断但已获得部分 usage 时按实际值结算。
- Provider 未给 usage 时使用模型 tokenizer 估算，并标记 `usage_source=estimated`。
- 同一 `request_id` 的结算必须幂等。

### 6.4 限流与并发

Redis 键按维度组织：

```text
rl:key:<access_key_id>:rpm:<window>
rl:user:<user_id>:rpm:<window>
conc:key:<access_key_id>
budget:<tenant>:<key>:<yyyy-mm>
revoked:key:<access_key_id>
conn:<connection_id>:version
```

通过 Lua 脚本原子执行：

- 检查 RPM。
- 获取并发槽。
- 检查预算预留上限。
- 写入本次请求预留。

流结束、客户端取消和内部错误都必须通过 `defer` 释放并发槽。释放操作幂等。

### 6.5 重试策略

- 仅在尚未向客户端发出字节时重试。
- 401 不重试，标记连接需处理。
- 429 与临时 5xx 可按 Provider 建议和默认退避重试。
- 客户端取消不重试。
- 已经输出任意流事件后不切换连接、不静默重放。
- 重试次数与总超时都有硬上限。

## 7. HTTP API

### 7.1 通用规则

控制面：

```text
Base URL: https://console.gbw3bao.com/api/v1
Auth: HttpOnly session cookie
Mutating requests: X-CSRF-Token
Content-Type: application/json
```

数据面：

```text
Base URL: https://api.gbw3bao.com/v1
Auth: Authorization: Bearer sk_syn_...
Content-Type: application/json
```

统一错误体：

```json
{
  "error": {
    "type": "invalid_request_error",
    "code": "model_not_allowed",
    "message": "This access key cannot use the requested model.",
    "param": "model",
    "request_id": "req_01..."
  }
}
```

不要向客户端返回 Provider Key、内部 SQL、堆栈或未清洗的上游响应体。

### 7.2 身份 API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/auth/github/start` | 发起 GitHub OAuth |
| GET | `/auth/github/callback` | 完成 GitHub OAuth |
| GET | `/auth/google/start` | 发起 Google OAuth |
| GET | `/auth/google/callback` | 完成 Google OAuth |
| POST | `/auth/register` | 邮件注册兼容入口，默认关闭 |
| POST | `/auth/verify-email` | 使用一次性 token 验证邮箱 |
| POST | `/auth/login` | 密码备用登录并设置 session |
| POST | `/auth/logout` | 撤销当前 session |
| POST | `/auth/password-reset/request` | 请求重置 |
| POST | `/auth/password-reset/confirm` | 完成重置 |
| GET | `/session` | 当前用户与空间 |
| PATCH | `/me` | 修改显示名称 |
| PATCH | `/me/password` | 修改密码 |
| GET | `/me/sessions` | 登录会话列表 |
| DELETE | `/me/sessions/{id}` | 撤销指定 session |
| DELETE | `/me` | 删除账户 |

OAuth 回调使用浏览器绑定 state Cookie。邮件注册接口默认关闭；显式启用时必须配置 SMTP，并保持防账户枚举响应。

### 7.3 Provider 与连接 API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/providers` | 可连接的 Provider 模板 |
| GET | `/connections` | 当前空间连接列表 |
| POST | `/connections` | 创建并验证连接 |
| GET | `/connections/{id}` | 连接详情 |
| PATCH | `/connections/{id}` | 修改名称、Base URL、默认模型 |
| POST | `/connections/{id}/verify` | 重新验证 |
| POST | `/connections/{id}/rotate-secret` | 验证并替换 Key |
| POST | `/connections/{id}/disable` | 停用 |
| POST | `/connections/{id}/enable` | 启用 |
| DELETE | `/connections/{id}` | 删除连接 |
| GET | `/connections/{id}/models` | 当前连接模型 |
| POST | `/connections/{id}/refresh-models` | 刷新目录 |

创建连接请求：

```json
{
  "provider": "openai",
  "label": "Personal OpenAI",
  "api_key": "sk-...",
  "base_url": "https://api.openai.com/v1"
}
```

创建连接响应不返回完整 Key：

```json
{
  "connection": {
    "id": "con_01...",
    "provider": "openai",
    "label": "Personal OpenAI",
    "secret_prefix": "sk-",
    "secret_last4": "8F2A",
    "status": "active",
    "last_verified_at": "2026-12-04T10:20:00Z"
  }
}
```

### 7.4 访问密钥 API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/access-keys` | 列表 |
| POST | `/access-keys` | 创建 |
| GET | `/access-keys/{id}` | 详情 |
| PATCH | `/access-keys/{id}` | 修改非密钥字段 |
| POST | `/access-keys/{id}/revoke` | 撤销 |
| DELETE | `/access-keys/{id}` | 删除元数据 |

创建请求：

```json
{
  "name": "Codex Desktop",
  "allowed_models": ["openai/gpt-5.6", "deepseek/deepseek-chat"],
  "monthly_budget_micros": 50000000,
  "rpm_limit": 60,
  "concurrency_limit": 2,
  "expires_at": null
}
```

创建响应仅在这一次包含 `secret`：

```json
{
  "access_key": {
    "id": "key_01...",
    "name": "Codex Desktop",
    "secret": "sk_syn_live_...",
    "key_prefix": "sk_syn_live_...",
    "created_at": "2026-12-04T10:30:00Z"
  }
}
```

### 7.5 模型目录 API

数据面 `GET /v1/models` 返回访问密钥实际可用的模型：

```json
{
  "object": "list",
  "data": [
    {
      "id": "openai/gpt-5.6",
      "object": "model",
      "created": 1790000000,
      "owned_by": "openai",
      "display_name": "GPT-5.6",
      "context_window": 400000,
      "capabilities": ["stream", "tools"]
    }
  ]
}
```

控制面 `/models` 返回更丰富的展示元数据，供前端选择模型和展示能力。

### 7.6 Responses API

首版：

```text
POST /v1/responses
```

请求体使用 OpenAI Responses 结构，其中 `model` 使用公共模型 ID。

```json
{
  "model": "openai/gpt-5.6",
  "input": "Reply with OK",
  "stream": true
}
```

响应要求：

- 非流式返回兼容 Responses 的对象。
- 流式返回 `text/event-stream`，保留标准事件名和顺序。
- 响应头包含 `x-syntropy-request-id`。
- 客户端断开时立即取消上游流。
- 上游 usage 存在时归一化为输入、缓存输入和输出 Token。
- 不把 Bifrost 内部字段暴露给客户端，除非该字段属于客户端协议本身。

### 7.7 用量 API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/usage/summary` | 指标卡 |
| GET | `/usage/timeseries` | 时间序列 |
| GET | `/usage/breakdown` | 模型、连接、密钥聚合 |
| GET | `/requests` | 请求元数据分页 |
| GET | `/requests/{request_id}` | 单请求详情 |
| GET | `/access-keys/{id}/usage` | 单密钥用量 |
| POST | `/feedback` | 当前用户提交反馈 |

筛选参数统一使用 `from`、`to`、`range`、`outcome`、`q`、`provider`、`model`、`connection_id`、`access_key_id`、`status` 和分页 cursor。

### 7.8 管理员 API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/admin/users` | 用户列表，含最近 30 天用量与平台统计 |
| GET | `/admin/usage` | 全平台跨时间范围用量、趋势、模型/Provider 分布与用户排行 |
| GET | `/admin/platform-connections` | 平台渠道列表 |
| POST | `/admin/platform-connections` | 创建并验证平台渠道 |
| PATCH | `/admin/platform-connections/{id}/routing` | 更新优先级和权重 |
| GET | `/admin/users/{id}` | 用户与连接摘要 |
| POST | `/admin/users/{id}/suspend` | 停用用户 |
| POST | `/admin/users/{id}/restore` | 恢复用户 |
| GET | `/admin/models` | 平台模型 |
| PATCH | `/admin/models/{id}` | 模型启停和元数据 |
| GET | `/admin/health` | 依赖探针延迟、平台渠道健康与 24 小时平台统计 |
| GET | `/admin/feedback` | 反馈列表与处理统计 |
| POST | `/admin/feedback/{id}/status` | 更新反馈状态和管理员备注 |
| GET | `/admin/syntropy-feedback` | Syntropy Master 上传的运行时反馈与统计 |
| GET | `/admin/request-logs` | 全平台请求日志，支持时间范围、结果、Provider、关键词和最终渠道 |
| GET | `/admin/audit` | 管理审计 |

## 8. 错误分类

| code | HTTP | 含义 |
| --- | --- | --- |
| `invalid_api_key` | 401 | 访问密钥无效 |
| `access_key_revoked` | 401 | 密钥已撤销 |
| `access_key_expired` | 401 | 密钥已过期 |
| `user_suspended` | 403 | 用户被停用 |
| `model_not_allowed` | 403 | 访问密钥无该模型权限 |
| `connection_required` | 409 | 没有可用模型连接 |
| `connection_disabled` | 409 | 连接被停用 |
| `provider_auth_failed` | 424 | 上游凭据失效 |
| `provider_rate_limited` | 429 | 上游限流 |
| `rate_limit_exceeded` | 429 | 网关 RPM 超限 |
| `concurrency_limit_exceeded` | 429 | 网关并发超限 |
| `budget_exhausted` | 402 | 预算已耗尽 |
| `model_not_found` | 404 | 模型不存在或未启用 |
| `unsupported_protocol` | 400 | 协议不受支持 |
| `invalid_request` | 400 | 请求体不合法 |
| `provider_unavailable` | 502 | 上游不可用 |
| `gateway_timeout` | 504 | 网关超时 |
| `internal_error` | 500 | 未分类内部错误 |

所有错误都带稳定的 `request_id`，并与服务端日志关联。

## 9. 观测与审计

### 9.1 指标

- 请求总数和按状态分类。
- 鉴权失败、权限失败、限流和预算拒绝数。
- Provider 请求成功率、429 率、首字延迟和总延迟。
- Token 与估算费用。
- 活跃流数量。
- Redis 限额检查延迟。
- 数据库凭据读取延迟。
- 后台聚合延迟和失败数。

指标标签不得包含 email、用户输入、完整 API Key、Provider Key 或 request body。

### 9.2 日志

- 普通访问日志记录 request_id、路由、状态码、耗时和匿名用户 ID。
- Provider 错误记录清洗后的 code、HTTP 状态和 upstream request id。
- 不记录 Authorization、Set-Cookie、API Key、Prompt 或 Response 正文。
- Panic 捕获必须过滤敏感字段。
- 管理员操作写独立审计日志。

### 9.3 Trace

- 跨越 gateway、provider engine 和 storage 的 trace 使用 request_id 关联。
- Trace attributes 不含 prompt、凭据和完整用户标识。
- 用户与租户使用内部 ID，不写邮箱。
- 上游域名可以记录，完整 URL 查询参数不记录。

## 10. 部署与高可用

```mermaid
flowchart TB
  Internet[Internet] --> WAF[WAF / DDoS / CDN]
  WAF --> ConsoleLB[Console API LB]
  WAF --> GatewayLB[Model Gateway LB]
  ConsoleLB --> ConsoleAPI1[console-api 1..N]
  GatewayLB --> Gateway1[model-gateway 1..N]
  ConsoleAPI1 --> PG[(PostgreSQL HA)]
  Gateway1 --> PG
  ConsoleAPI1 --> Redis[(Redis HA)]
  Gateway1 --> Redis
  ConsoleAPI1 -. optional .-> SMTP[Email Provider]
  Browser[Browser] --> GitHub[GitHub OAuth]
  Browser --> Google[Google OAuth]
  ConsoleAPI1 --> OAuthEgress[OAuth Egress Relay]
  Gateway1 --> Providers[LLM Providers]
  Worker[worker 1..N] --> PG
  Worker --> Redis
```

要求：

- `console-api` 与 `model-gateway` 无本地持久状态。
- 模型网关至少两个副本，滚动发布时优雅排空 SSE。
- 负载均衡器关闭响应缓冲，SSE 空闲超时大于最长合理静默间隔。
- PostgreSQL 使用 HA 和自动备份。
- Redis 使用 HA 或托管服务，限流脚本要求主节点一致性。
- KMS 或 HSM 管理 KEK。
- 数据库、Redis、KMS 和邮件服务都不暴露公网。
- Provider 出口使用受控 NAT 或出口代理，不用于规避 Provider 风控。
- 模型网关和管理 API 使用独立 WAF 策略和速率上限。

## 11. 配置

环境变量或配置文件中至少包含：

- 公开 Base URL。
- 数据库连接与 TLS 设置。
- Redis 连接与命名空间。
- Session 签名与 API Key 查找密钥。
- KMS key ID 与本地开发静态密钥模式。
- GitHub 与 Google OAuth Client ID / Secret。
- 可选 OAuth 出口中继地址，仅映射 token 与 JWK 请求。
- 可选 SMTP 配置。
- Provider Engine 超时与并发。
- 请求体硬上限。
- 允许的 Provider Base URL 域名。
- 日志级别与敏感字段策略。
- 数据保留时长。

生产模式禁止自动读取 `.env`。密钥只从 secret manager 注入。

## 12. 测试策略

### 12.1 后端单元测试

- 邮箱归一化与密码校验。
- Session 轮换、过期和撤销。
- API Key 哈希与常量时间比较。
- 凭据加密和解密的 AAD 绑定。
- 模型与访问密钥授权。
- 预算和额度计算。
- 错误映射和敏感字段过滤。
- 流断开的并发槽释放。

### 12.2 集成测试

- PostgreSQL 事务与唯一约束。
- Redis Lua 原子限额和并发释放。
- 连接验证、轮换、撤销与缓存失效。
- 请求事件幂等写入。
- 后台日聚合重算。

### 12.3 Provider 契约测试

使用本地 mock OpenAI 与 DeepSeek 服务：

- 非流式 Responses。
- 流式 SSE。
- 工具调用。
- 401、429、5xx、超时。
- 客户端在首字节前取消。
- 客户端在流中取消。
- usage 缺失和 usage 存在。
- 上游 stream 中途断开。

### 12.4 端到端测试

- GitHub / Google 自动注册与登录；未配置 SMTP 时确认邮件流程不可达。
- 绑定 Provider、验证 Key、创建访问密钥。
- 使用真实本地 mock Provider 通过 `/v1/responses` 发起流式请求。
- 在前端撤销访问密钥后，下一次请求被拒绝。
- 管理员停用用户后，用户请求被拒绝。
- 删除连接后，授权变更立即生效。
- 多网关副本下预算与并发计数一致。
- 滚动重启时已有 SSE 连接可完成或明确失败，不产生无限重连。

### 12.5 安全测试

- 越权读取其他空间连接。
- 猜测和枚举 API Key。
- CSRF。
- SQL 注入。
- SSRF 自定义 Base URL。
- 日志和错误响应泄露 Key。
- 管理员凭据读取尝试。
- 会话固定与重置 token 重放。
- 速率限制绕过。

## 13. 里程碑

### M0 设计确认与技术 spike

- 确认本设计。
- 固定 Bifrost Core 版本。
- 完成 Direct Key、Responses、SSE、DeepSeek 转换的 spike。
- 产出 OpenAPI 初稿和可运行 mock server。

验收：本地真实调用 mock Provider，流式事件符合 Codex 所需形状。

### M1 身份与控制面基础

- Go 服务和迁移框架。
- 用户、空间、session、邮箱验证。
- 连接 CRUD 与凭据加密。
- Provider Key 验证。
- 访问密钥创建与撤销。

验收：API 集成测试和凭据泄露测试通过。

### M2 模型数据面

- `/v1/models`。
- `/v1/responses` 非流式与流式。
- Redis RPM、并发和预算。
- 请求记录与错误映射。
- 取消请求。

验收：mock OpenAI 与 DeepSeek 契约测试通过。

### M3 用户控制台

- 登录、向导、概览。
- 模型连接列表与详情。
- 访问密钥创建与正文一次性展示。
- 用量与请求页。
- 响应式与键盘可访问性。

验收：浏览器 E2E 使用 mock API 完成完整用户流程。

### M4 管理员与运维

- 用户停用。
- 模型启停和价格表。
- 健康页。
- 管理审计。
- Prometheus、trace 和告警。

验收：管理员无法读取用户 Key，停用和配置变更实时生效。

### M5 公网 Beta

- PostgreSQL、Redis、KMS、邮件和 WAF。
- 网关与 Console API 多副本。
- SSE 压测、取消与滚动升级。
- 数据保留和删除任务。
- 故障演练和恢复手册。

验收：公网测试环境完成真实用户流程、容量测试和撤销演练。

## 14. 首版验收矩阵

| 能力 | 验收 |
| --- | --- |
| 用户身份 | GitHub / Google 自动建号、OAuth 登录、可选密码恢复、撤销 session |
| 空间隔离 | 任意跨空间 ID 读取返回 404 或 403 |
| 连接 | OpenAI/DeepSeek Key 验证、轮换、停用、删除 |
| 凭据 | 数据库只存密文，API/日志/前端无完整 Key |
| 访问密钥 | 一次性展示、模型范围、预算、RPM、并发、过期、撤销 |
| 网关 | `/v1/models`、`/v1/responses`、流式、取消、usage |
| 用量 | 请求、Token、费用、延迟、错误可查询 |
| 管理 | 用户停用、模型启停、审计、无凭据读取 |
| 部署 | 两个公开服务、Bifrost 不暴露、HA 可滚动升级 |
| 安全 | CSRF、越权、SSRF、日志泄露、重放和限流测试 |

## 15. 设计风险与待验证项

1. Bifrost Core 当前的 Direct Key 模式能否在不注册全局 Key 的情况下完整支持 Responses 和流式 usage。
2. Bifrost Core 的 HTTP 协议适配代码是否可从 transport 层复用，还是需要在 `gatewayhttp` 单独维护。
3. Codex 对 Responses 事件顺序、工具调用和取消的具体要求，需要用固定 Codex 版本做真实契约测试。
4. DeepSeek 的 Responses 转换是否覆盖目标模型和推理字段。
5. SSE 在 WAF、负载均衡和反向代理下的空闲超时与缓冲行为。
6. 多副本下预算预留与 usage 结算的幂等性和最终一致性。
7. 管理员恢复账户、删除账户和数据保留之间的状态转换。
8. KMS 故障时凭据读取是否 fail-closed，以及降级策略是否可接受。

## 16. 待确认决策

- 正式域名与品牌名。
- 是否允许公开注册，或首版使用邀请码。
- OpenAI 与 DeepSeek 之外的首批 Provider。
- API 使用纯 BYO 预算，还是同时预留平台余额字段。
- 公开模型 ID 是否固定采用 `provider/model`。
- 数据保留周期和删除宽限期。
- 是否首版就支持团队空间。
- 是否要求管理员登录使用 TOTP。

