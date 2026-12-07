# Syntropy Model Gateway 安全与运维手册

- 日期：2026-12-04
- 适用范围：控制台、模型数据面、PostgreSQL、Redis、OAuth 出口、可选邮件和 Provider 凭据

## 信任边界

```mermaid
flowchart LR
  Browser[Browser] -->|HttpOnly session + CSRF| Nginx
  Client[SDK / Codex] -->|Bearer sk_syn| Nginx
  Nginx --> Console[console-api]
  Nginx --> Gateway[model-gateway]
  Console --> PG[(PostgreSQL)]
  Console --> Redis[(Redis)]
  Gateway --> PG
  Gateway --> Redis
  Gateway --> Bifrost[Bifrost Core]
  Bifrost --> Providers[OpenAI / DeepSeek]
  Console -. optional .-> SMTP[SMTP]
  Browser -->|OAuth authorization code| GitHub[GitHub OAuth]
  Browser -->|OAuth authorization code| Google[Google OAuth]
  Console -->|Token and JWK requests| Egress[OAuth Egress Tunnel]
  Egress --> GitHub
  Egress --> Google
```

- 浏览器只持有 session Cookie、CSRF Token 和一次性访问密钥。
- 访问密钥只以 HMAC 保存，完整值只出现在创建响应中。
- Provider Key 使用 AES-256-GCM 加密，AAD 绑定 tenant、connection、provider 和 key version。
- 管理员 API 不提供 Provider Key 读取接口。
- Redis 不可用时鉴权和配额检查 fail-closed。
- PostgreSQL 与 Redis 不映射到宿主机公网地址。
- staging 入口默认绑定 `127.0.0.1`，通过 SSH 隧道验收。

## 生产网络要求

1. 公网入口必须在 HTTPS 反向代理、负载均衡或 WAF 之后。
2. `APP_ENV=production` 时，控制台与网关 URL 必须使用 HTTPS。
3. `COOKIE_SECURE=true`，`EXPOSE_DEV_EMAIL_TOKENS=false`。OAuth 登录不要求 SMTP；启用邮件注册时才要求 `EMAIL_MODE=smtp`。
4. Provider Base URL 允许公开 HTTPS 中转地址。生产环境拒绝 loopback、RFC1918、link-local、`.local`、`.internal`、云元数据地址和非 443 端口。`ALLOW_PRIVATE_PROVIDER_URLS=false` 仅允许 staging 使用私网上游。
5. PostgreSQL、Redis、OAuth Client Secret 和可选 SMTP 凭据从受控环境或 secret manager 注入，不进入镜像或 Git。
6. `/v1/` 反向代理必须关闭响应缓冲，并为 SSE 设置足够长的读取超时。

## Secret 管理

必须独立生成并备份：

- `SESSION_SECRET`
- `ACCESS_KEY_HMAC_SECRET`
- `CREDENTIAL_ENCRYPTION_KEY`
- PostgreSQL 密码
- Redis 密码
- 可选 SMTP 密码
- `GITHUB_OAUTH_CLIENT_SECRET`
- `GOOGLE_OAUTH_CLIENT_SECRET`

`SESSION_SECRET` 或 `ACCESS_KEY_HMAC_SECRET` 丢失会让现有 session 或访问密钥失效。
`CREDENTIAL_ENCRYPTION_KEY` 丢失会让全部 Provider Key 无法解密。备份必须加密，
限制到最少操作人员，并在恢复演练中验证。

当前版本只从环境变量加载一个凭据加密密钥版本。密钥轮换需要同时增加
多版本 keyring 和重加密任务。在实现该能力前，不应直接替换
`CREDENTIAL_ENCRYPTION_KEY`。

## 凭据操作

### 新建 Provider 连接

1. Provider client 使用待验证 Key 请求模型目录。
2. 验证成功后生成 connection ID。
3. 使用 AAD 绑定字段加密 Key。
4. 数据库只保存 ciphertext、nonce、版本、前缀和末四位。
5. 响应不包含 ciphertext、nonce 或完整 Key。

### 轮换 Provider Key

1. 使用新 Key 验证 Provider。
2. 验证成功后原子替换 ciphertext、nonce、版本和末四位。
3. 记录不包含 Key 的审计事件。
4. 旧 Key 应在 Provider 控制台单独撤销。

### 撤销访问密钥

控制台撤销后，下一次数据面请求立即因 `revoked_at` 被拒绝。撤销不会删除历史用量，
管理员可以在请求元数据中继续审计。

### 停用用户

管理员停用用户后，所有浏览器 session 被撤销，现有访问密钥在下一次请求时返回
403 `user_suspended`。正在执行的流需要由运营人员或上游超时结束，接口不会复用该
用户的新请求。

## 日常检查

- `/readyz` 同时检查 PostgreSQL 和 Redis。
- 管理健康页检查 PostgreSQL、Redis 和进程内 Bifrost readiness。
- 关注 Provider 401/403 比例、429 比例、P95 延迟、首次 Token 延迟和流中断率。
- 定期检查 `provider_auth_failed`、`budget_exhausted` 与管理员停用审计。
- 对访问密钥创建、Provider Key 轮换和用户停用设置告警。

## 备份与恢复

- 每日全量 PostgreSQL 备份，并保留可独立恢复的增量日志。
- 备份加密后存放到与生产账号隔离的存储。
- Redis 只保存限额、并发和短期状态。恢复后应重新计算或允许短期保守限制。
- 恢复演练至少验证数据库 schema、登录、Provider Key 解密、访问密钥鉴权和 SSE。
- 删除 Provider 连接后数据库密文会被清空，恢复旧备份时必须同步评估密钥暴露窗口。

## 安全事件处置

### Provider Key 疑似泄漏

1. 在 Provider 控制台撤销泄漏 Key。
2. 在网关执行连接 Key 轮换或停用连接。
3. 检查该连接最近 24 小时请求元数据和 Provider 侧账单。
4. 保留数据库和审计备份，避免覆盖现场。

### 访问密钥泄漏

1. 立即撤销访问密钥。
2. 检查该密钥的请求状态、来源时间、模型和 Token 用量。
3. 如果用户密码也可能泄漏，重设密码并撤销其他 session。

### 加密密钥疑似泄漏

1. 隔离数据库和备份访问权限。
2. 在 Provider 侧轮换全部相关 Key。
3. 在实现多版本 keyring 后执行全量重加密。
4. 当前版本应将全部 Provider 连接停用，直到完成人工处置。

## 已验证的安全性质

- Provider Key 响应清洗。
- 访问密钥只保存 HMAC。
- 跨租户连接读取返回 404。
- CSRF 和 Origin 校验。
- 用户停用后数据面立即拒绝。
- 访问密钥撤销后立即拒绝。
- Redis 不可用时配额与登录限流返回 unavailable 的 fail-closed 路径由单元测试覆盖，部署 readiness 同步检查 Redis。
- Provider 内部字段不会透传到客户端。
- GitHub 与 Google OAuth 都使用各自独立的随机 state Cookie，只接受已验证邮箱。
- Google 登录额外校验 ID Token 的签名、issuer、audience 和 `email_verified=true`。
- 外部身份以 `(provider, subject)` 唯一，同一 provider 对同一用户也只能绑定一次。
- GitHub、Google 的真实授权、错误回调、已有身份复用与管理员身份保留已在公网环境验证。
- 中国大陆部署的 OAuth 跳板只转发四个固定主机名，TLS 仍由原始 Provider 域名校验；中继不承载 Provider API Key。
- `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` 返回 `No vulnerabilities found.`
