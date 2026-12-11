# Syntropy Model Gateway 部署手册

- 日期：2026-12-06
- 目标：独立到可部署到公网的单网关服务
- 默认 Compose 项目：`syntropy-gateway-prod`
- 默认 staging 入口：远端 `127.0.0.1:18088`
- 生产容器数：5（Nginx、console-api、model-gateway、PostgreSQL、Redis）
- 控制台域名：`https://console.gbw3bao.com`
- API 域名：`https://api.gbw3bao.com/v1`

## 构建环境

- Go：`1.27.4`
- Node.js：22
- PostgreSQL：17
- Redis：7.4
- Nginx：1.27
- Docker Compose：2.40 或更新版本

`Dockerfile` 使用以下构建镜像：

```text
node:22-alpine
golang:1.27.4-alpine
alpine:3.22
```

运行时镜像不包含 Go、Node.js、源码、`.env` 或 Provider Key。应用进程使用非 root
用户，Compose 服务设置 `no-new-privileges`。PostgreSQL 和 Redis 只在内部 Docker
网络开放。

## 目录与文件

```text
Dockerfile
docker-compose.production.yml
docker-compose.staging.yml
deploy/nginx.production.conf
deploy/nginx.conf
deploy/syntropy-oauth-egress-tunnel.service
deploy/sshd-gateway-ports.conf
web/public/privacy.html
web/public/terms.html
.env
migrations/
docs/openapi-model-gateway.v1.yaml
```

`.env` 权限应为 `600`，且不能进入 Git、镜像或日志归档。

## 首次启动

### 1. 准备环境

```bash
cp .env.example .env
chmod 600 .env
openssl rand -hex 32
openssl rand -base64 32
```

将随机值写入 `.env` 中的对应字段。生产环境使用以下公网地址：

```dotenv
CONSOLE_ORIGIN=https://console.gbw3bao.com
GATEWAY_PUBLIC_URL=https://api.gbw3bao.com/v1
```

### 1.1 配置 Syntropy 问题自动上报

控制台的“上报 Syntropy 问题”需要服务端 GitHub Token。在目标仓库创建 Fine-grained PAT，仅授予 Issues: write，并写入服务器 `.env`：

```dotenv
SYNTROPY_GITHUB_ISSUE_TOKEN=github_pat_REPLACE
SYNTROPY_GITHUB_ISSUE_REPO=Ch3nYe/Syntropy
```

生产主机无法直接访问 `api.github.com` 时，通过现有反向隧道填写：

```dotenv
SYNTROPY_GITHUB_ISSUE_API_CONNECT_ADDR=172.17.0.1:18093
```

令牌只进入 `console-api` 容器环境，浏览器只能调用本站 `POST /api/v1/feedback`。未设置令牌时入口隐藏，接口返回 `503`，不会在 SmartPool 本地创建反馈记录。发布后用一个测试账号提交最短 10 字的问题，确认响应含 `issue_url`，再在目标仓库核对 Issue 正文、标题前缀和页面路径。

### 2. 校验生产 Compose

```bash
GATEWAY_IMAGE=syntropy-model-gateway:REPLACE_VERSION \
docker compose --env-file .env -f docker-compose.production.yml config --quiet
```

### 3. 启动生产服务

```bash
GATEWAY_IMAGE=syntropy-model-gateway:REPLACE_VERSION \
docker compose --env-file .env -f docker-compose.production.yml up -d
```

生产固定运行以下 5 个容器：

- `nginx` 提供公网入口与路径分流。
- `console-api` 提供登录、Provider 连接、访问密钥、用量和管理接口。
- `model-gateway` 提供 `/v1/models`、`/v1/responses` 和 SSE 数据面。
- `postgres` 保存用户、加密凭据、用量和审计数据。
- `redis` 保存限额、并发槽位、预算预留和登录限流状态。

需要执行 Provider 契约回归时，可仅在 staging 显式启用 mock profile：

```bash
docker compose --env-file .env -f docker-compose.staging.yml --profile mock up -d --build
```

mock profile 会增加第 6 个 `mock-provider` 容器，只用于 staging 验收，生产启动命令不得包含
`--profile mock`。

### 4. 发布镜像构建

生产主机只运行已经验证的镜像，不在公网主机上编译 Go 或 Node.js。当前 v11 发布由
`kalinux_99`（`jacks@192.168.1.99`）完成，避免编译缓存和链接阶段挤占生产主机的内存与
CPU。当前 v11 构建目录为 `/home/jacks/syntropy-build-admin-v11-20261206`。

```bash
cd /home/jacks/syntropy-build-admin-v11-20261206
sudo docker build --build-arg REGISTRY=docker.m.daocloud.io/ -t syntropy-model-gateway:20261206-admin-v11 .
sudo docker save syntropy-model-gateway:20261206-admin-v11 | gzip -9 > /home/jacks/syntropy-model-gateway-20261206-admin-v11.tar.gz
sha256sum /home/jacks/syntropy-model-gateway-20261206-admin-v11.tar.gz
```

把镜像归档和部署脚本上传到可连接生产主机的跳板机，再由跳板机 `.scp` 到生产主机的
`/tmp`。生产机只执行 `docker load`、Compose 校验、数据库备份和服务替换。发布脚本必须
校验镜像归档 SHA-256、加载后的创建时间和镜像标签，并保留上一版镜像标签与 PostgreSQL 备份。
生产机的 containerd 镜像存储可能生成与构建机不同的本地镜像 ID，因此不能把构建机 ID 当作跨主机校验值。

### 5. 检查健康状态

```bash
curl -fsS http://127.0.0.1:18088/healthz
curl -fsS http://127.0.0.1:18088/readyz
docker compose --env-file .env -f docker-compose.production.yml ps
```

### 6. 建立 SSH 隧道

当 `PUBLIC_BIND=127.0.0.1` 时，从本地建立隧道：

```bash
ssh -N -L 18088:127.0.0.1:18088 -p 2222 jacks@example-host
```

浏览器访问 `http://127.0.0.1:18088/`。这种模式下的 session、密码和 Provider Key
不会以明文 HTTP 经过公网。

## 公网 HTTPS

1. 为 `console.gbw3bao.com` 与 `api.gbw3bao.com` 创建 A/AAAA 记录，指向生产入口。
2. 在入口服务器签发覆盖两个主机名的 SAN 证书，默认保存到
   `/etc/letsencrypt/live/console.gbw3bao.com/`。
3. `docker-compose.production.yml` 把 `/etc/letsencrypt` 只读挂载给 Nginx，入口容器监听
   宿主机 TCP 80 和 443。
4. Nginx 在 80 端口提供 ACME challenge 并把其他请求重定向到 HTTPS。
5. `/v1/` 已关闭 buffering，读取超时覆盖 `STREAM_IDLE_TIMEOUT`。
6. 保持 `COOKIE_SECURE=true`，两个公网 URL 均使用 HTTPS。
7. 验证证书链、HSTS、SSE keep-alive 和登出后的 Cookie 清理。
8. Nginx 按 host 路由，控制台主机不开放 `/v1`，API 主机除 `/v1` 和健康检查外返回 404。

中国内地云主机必须为根域名完成 ICP 备案。未备案域名在阿里云北京等内地机房会被运营商入口
拦截，HTTP 返回 `Non-compliance ICP Filing`，HTTPS 可能在 TLS SNI 阶段直接连接重置。该限制
发生在 Nginx 之前。需要即时上线时应使用境外或香港入口，或者完成备案后再将 A/AAAA 记录
指向内地服务器。

## GitHub / Google / 蓝信 OAuth 登录

控制台以蓝信、GitHub 和 Google 为主登录方式。GitHub 与 Google 只接受已验证邮箱。蓝信使用组织开放的站点扫码 OAuth，以 `staffId` 作为稳定身份，邮箱缺失时使用由 `staffId` 派生的内部占位地址。三个 Provider 首次登录默认创建个人用户和个人空间，不再发送验证邮件。公开邮箱注册保持关闭，管理员密码入口只用于应急登录。

### GitHub OAuth

1. 在 GitHub 的 `Settings -> Developer settings -> OAuth Apps` 新建 OAuth App。
2. Homepage URL 填写 `https://console.gbw3bao.com`。
3. Authorization callback URL 填写 `https://console.gbw3bao.com/api/v1/auth/github/callback`。
4. 在服务器 `.env` 配置 Client ID、Client Secret 和自动注册开关。

```dotenv
GITHUB_OAUTH_CLIENT_ID=REPLACE_WITH_GITHUB_CLIENT_ID
GITHUB_OAUTH_CLIENT_SECRET=REPLACE_WITH_GITHUB_CLIENT_SECRET
GITHUB_OAUTH_ALLOW_SIGNUP=true
```

### Google OAuth

1. 在 Google Cloud 创建项目，进入 `Google Auth Platform`。
2. 配置外部用户类型、应用名称与用户支持邮箱。
3. 应用首页填写 `https://console.gbw3bao.com`，隐私政策填写 `https://console.gbw3bao.com/privacy.html`，服务条款填写 `https://console.gbw3bao.com/terms.html`。
4. 创建 `Web 应用` OAuth 客户端。Authorized JavaScript origin 为 `https://console.gbw3bao.com`，Redirect URI 为 `https://console.gbw3bao.com/api/v1/auth/google/callback`。
5. 完成品牌配置后，将发布状态从“测试”切换为“正式”。只申请 `openid email profile`，不会读取 Gmail、Drive 等数据。

```dotenv
GOOGLE_OAUTH_CLIENT_ID=REPLACE_WITH_GOOGLE_CLIENT_ID
GOOGLE_OAUTH_CLIENT_SECRET=REPLACE_WITH_GOOGLE_CLIENT_SECRET
GOOGLE_OAUTH_ALLOW_SIGNUP=true
```

### 蓝信扫码登录

1. 在蓝信开发者中心创建自建应用，获取 App ID、App Secret、开放平台网关地址和授权页地址。
2. 在应用的“可信域名”中添加 `https://console.gbw3bao.com/api/v1/auth/lanxin/callback`。若部署在其他域名，请按实际控制台地址替换。
3. 在服务器 `.env` 配置应用凭证。授权页和网关地址随蓝信部署实例变化，必须从应用详情页填写完整地址；四项配置齐全后登录入口才会显示。

```dotenv
LANXIN_OAUTH_APP_ID=REPLACE_WITH_LANXIN_APP_ID
LANXIN_OAUTH_APP_SECRET=REPLACE_WITH_LANXIN_APP_SECRET
LANXIN_OAUTH_ALLOW_SIGNUP=true
LANXIN_OAUTH_AUTHORIZE_URL=REPLACE_WITH_LANXIN_AUTHORIZATION_PAGE_URL/oauth2/authorize
LANXIN_OAUTH_API_BASE_URL=REPLACE_WITH_LANXIN_OPEN_API_GATEWAY_URL/open/apigw
```

控制台跳转到蓝信授权页 `/oauth2/authorize`，用户用蓝信客户端扫码并确认。蓝信回传一次性 `code` 和 `state`，服务端校验 state Cookie 后调用 `/v1/usertoken/create` 换取人员 Token，再读取 `/v1/users/fetch` 的 `staffId`、姓名、登录名和邮箱。应用 Token 在进程内缓存，并在到期前五分钟刷新。

生产环境要求授权页和网关地址都是 HTTPS。`LANXIN_OAUTH_ALLOW_SIGNUP=false` 时，只有已关联的蓝信身份或已存在邮箱的账号可以登录。

### 中国大陆网络下的 OAuth 出口

生产主机位于北京，访问 GitHub token 端点会超时，且无法直接连接 Google token 与 JWK 端点。浏览器侧仍直接访问 GitHub 或 Google，只有服务端四个固定 OAuth 请求经过一台可访问外部网络的跳板机：

| 本地地址 | 上游 |
| --- | --- |
| `172.17.0.1:18090` | `oauth2.googleapis.com:443` |
| `172.17.0.1:18091` | `www.googleapis.com:443` |
| `172.17.0.1:18092` | `github.com:443` |
| `172.17.0.1:18093` | `api.github.com:443` |

跳板机通过 SSH 反向隧道把这些端口发布到生产主机的 Docker 网关地址。服务单元见 `deploy/syntropy-oauth-egress-tunnel.service`。生产主机 SSH 使用 `deploy/sshd-gateway-ports.conf` 的 `GatewayPorts clientspecified`，只允许隧道绑定 Docker 网关地址，不绑定公网网卡。

```dotenv
GITHUB_OAUTH_TOKEN_CONNECT_ADDR=172.17.0.1:18092
GITHUB_OAUTH_API_CONNECT_ADDR=172.17.0.1:18093
GOOGLE_OAUTH_TOKEN_CONNECT_ADDR=172.17.0.1:18090
GOOGLE_OAUTH_JWKS_CONNECT_ADDR=172.17.0.1:18091
```

应用只对上述四个固定主机名改写拨号地址，TLS SNI 和证书校验仍使用原始 Provider 域名。中继不接收 Provider API Key，也不代理模型数据面。连接地址必须是 loopback 或 RFC1918 私网地址。

### 登录流程

- 每个 Provider 使用独立的 HttpOnly、Secure、SameSite=Lax state Cookie，回调后立即清除。
- GitHub 通过 `read:user user:email` 读取主邮箱或已验证邮箱；Google 校验 ID Token 的签名、issuer、audience 与 `email_verified=true`。
- 外部身份以 `(provider, subject)` 唯一保存。相同已验证邮箱会关联已有账号，同一 Provider 对同一用户最多绑定一次。
- 新用户直接是 `active` 状态，邮箱已验证，并在同一事务中创建个人空间。
- 回调成功后建立与密码登录相同的 HttpOnly session，随后跳转到 `/app/overview`。
- 失败时返回登录页的稳定错误码，不把 Provider 原始错误或令牌内容展示给浏览器。

## 生产配置约束

生产启动会拒绝以下配置：

- `APP_ENV=production` 但控制台或网关 URL 不是 HTTPS。
- `COOKIE_SECURE=false`。
- `EXPOSE_DEV_EMAIL_TOKENS=true`。
- `EMAIL_MODE` 不是 `log` 或 `smtp`。
- `SMTP_TLS_MODE=none`。
- OAuth 中继地址不是 loopback 或 RFC1918 私网地址。
- 启用蓝信登录但授权页或开放平台网关不是 HTTPS。

Provider 连接支持官方地址、公开 HTTPS 兼容中转地址和显式启用的私网地址。私网模式需要在生产环境显式设置 `ALLOW_PRIVATE_PROVIDER_URLS=true`，云元数据主机仍会被拦截。

`EMAIL_MODE=log` 表示不发送邮件，OAuth 登录和自动注册不受影响。只有启用邮件自助注册时才要求 `EMAIL_MODE=smtp`；密码恢复也只在该模式下展示。公开注册默认关闭，生产环境依靠 GitHub / Google OAuth 自动建号。

## 升级

1. 备份 PostgreSQL。
2. 在 `kaLinux` 构建并导出镜像，校验 SHA-256 后上传到跳板机。
3. 把镜像归档和部署脚本传到生产主机 `/tmp`，不在生产机执行源码构建。
4. `docker load` 后校验镜像标签和创建时间，再更新 Compose 中 `console-api` 与
   `model-gateway` 的镜像标签。
5. 使用 `--force-recreate` 替换 `console-api` 和 `model-gateway`，确保同名版本标签不会复用旧容器。
6. 观察 5xx、424、429、SSE 中断和数据库连接数。
7. 保留上一版镜像用于回滚。

迁移由 `console-api` 在启动时通过 PostgreSQL advisory lock 执行。`model-gateway`
不执行迁移，避免两个服务并发修改 schema。

## 回滚

1. 停止新版本副本。
2. 恢复上一版镜像。
3. 如果迁移包含破坏性 schema 变更，先按迁移说明恢复数据库备份。
4. 验证 session、Provider Key 解密、访问密钥鉴权、模型列表和非流式/流式请求。

## 备份

- 每日备份 PostgreSQL。
- 加密备份 `CREDENTIAL_ENCRYPTION_KEY`、`SESSION_SECRET` 和
  `ACCESS_KEY_HMAC_SECRET`。
- Redis 只保存短期配额状态，可按需要重建。
- 恢复后执行 `/readyz` 与一次完整的 mock 请求。

## 冒烟测试

```bash
# 模型目录
curl -fsS http://127.0.0.1:18088/v1/models \
  -H "Authorization: Bearer sk_syn_live_REPLACE"

# 非流式 Responses
curl -fsS http://127.0.0.1:18088/v1/responses \
  -H "Authorization: Bearer sk_syn_live_REPLACE" \
  -H "Content-Type: application/json" \
  -d '{"model":"openai/gpt-5-codex","input":"Reply with OK"}'

# SSE
curl -N http://127.0.0.1:18088/v1/responses \
  -H "Authorization: Bearer sk_syn_live_REPLACE" \
  -H "Content-Type: application/json" \
  -d '{"model":"openai/gpt-5-codex","input":"Stream OK","stream":true}'
```

## 2026-12-05 多 Provider 发布候选

发布镜像在 `kaLinux` 构建，镜像标签为 `syntropy-model-gateway:20261205-multi-v5`，
镜像 ID 为 `sha256:d1eebb1119e0d18547117a1867ce071614bd1a8347cdaa90006e947f84427925`。
导出的镜像归档 SHA-256 为
`f0856f218b8af31dfa2d427f9ec918d7c0bf0e556ed4e199adf2a1725f03a647`，大小
`116456086` bytes。归档和 `deploy-image-multi-v5-20261205.sh` 已上传到跳板机
`ai.gbw3bao.com:/tmp/`，脚本已通过 `bash -n` 校验。

隔离 staging 使用独立 Compose 项目 `syntropy-gateway-multi-test`，固定 6 个容器（生产
不启动 mock）。验收结果：

- 同时存在 2 条 OpenAI 连接和 1 条 DeepSeek 连接，3 条连接均 healthy，每条发现 5 个上游模型。
- 未建档模型自动成为 `provider/model` 路由；Bifrost 的 Provider 前缀只保留一层，公开 ID 为
  `openai/gpt-5.1`、`deepseek/gpt-5.1` 等。
- 同一访问密钥同时授权两个 Provider 的模型后，`/v1/models` 只返回授权模型；两个模型均完成
  非流式 Responses 请求并返回 `200`。
- SSE 返回 `200 text/event-stream`，包含 `response.created` 与 `response.completed`。
- 未授权模型返回 `403 model_not_allowed`；无访问密钥和无效访问密钥均返回 `401 invalid_api_key`。
- 连续 20 次混合调用两个 Provider 全部成功，平均耗时约 81 ms。
- 从 staging 访问真实 `https://api.openai.com/v1` 已完成 DNS、TLS 和 HTTP 调用；无效 Key
  被正确映射为认证失败且没有保存连接。成功的真实模型响应仍需用户提供有效 Provider Key 后验收。
- 1024、1280、1440 桌面视口下主要控制台页面均无横向溢出；添加连接抽屉直接展示 Base URL。

该次验收时生产入口仍指向 `101.200.59.91`。实例随后在“生产机源码编译”尝试后出现 SSH
banner 超时和 HTTP 超时，因此 `20261205-multi-v5` 没有应用到该实例。当前生产实例、域名和
最新发布结果见下节“当前生产发布记录”。

## 2026-12-08 生产发布记录

验证日期：2026-12-08。生产入口仍为 `https://console.gbw3bao.com` 与
`https://api.gbw3bao.com/v1`，部署目录为 `/opt/syntropy-model-gateway-api`，Compose 项目为
`syntropy-gateway-api`。

### v3 构建与镜像

- **发布镜像** `syntropy-model-gateway:20261208-failover-logs-v3`
- **构建机** `kalinux_99`，用户 `jacks`，地址 `192.168.1.99`
- **构建目录** `/home/jacks/syntropy-build-failover-logs-v3-20261208`
- **源码归档** `.build/smartpool-failover-logs-v3-20261208.tar.gz`，SHA-256 为
  `48e0529a393f895af1ca8813da1d48b73f3773704599d3bd0df397c85db4f5b9`
- **构建机镜像 ID** `sha256:ca8c7b8d0d9a88257cbd9201ee143b2f43c36257d2cd1bede8f3d961ad1b6710`
- **生产镜像 ID** `sha256:652b2f718015adfa9709409a25c2b3f09d92c9d44e9eb352e4901d81efbb4cf4`
- **镜像创建时间** `2026-12-08T23:05:54.114074717+08:00`
- **镜像归档** `/home/jacks/syntropy-model-gateway-20261208-failover-logs-v3.tar.gz`
- **归档 SHA-256** `b30fd3b4d305448669491fb8e5969c4df5fcd865da87271497f07df33f74945b`
- **回滚标签** `syntropy-model-gateway:rollback-before-failover-logs-v3-20261208T150728Z`，
  指向最终发布前的 v2 镜像
- **数据库备份**
  `/opt/syntropy-model-gateway-api/backups/failover-logs-20261208T145932Z`，`postgres.dump`
  SHA-256 为 `442bf0808c5a54b02d38ae35599a76142cc653cceb057bd8343f3198e0b9db75`

同日先发布 `health-feedback-v1` 与 `failover-logs-v1/v2`，其中 v1/v2 的前端响应式问题已由 v3
覆盖。所有中间镜像和专用回滚标签仍保留在生产机。v3 与备份前版本之间没有新增 schema 变更。

### 本次生产能力

- 系统状态接口补充检查时间、依赖探针延迟、平台渠道可用性、路由优先级与权重、模型数量、
  最近验证时间和错误分类，并聚合需要关注的异常。
- 系统状态页支持全量渠道检查与单渠道检查，已验证渠道不会被检查操作误启用；桌面和移动端
  均展示服务延迟、运行态势和渠道健康。
- 同一模型存在多个可用渠道时，网关按优先级分组和权重选择首选渠道。上游认证失败、模型缺失、
  限流或 5xx 等可切换错误会自动尝试后续渠道，单次请求最多 3 个候选。客户端参数错误和已开始
  输出的 SSE 不会重放。
- 请求日志支持服务端时间范围、结果类型、Provider 和关键词筛选，返回最终使用的渠道 ID，
  页面支持 15 秒实时刷新、最终渠道展示和当前结果 CSV 导出。
- `0011_syntropy_feedback.sql` 已应用，Syntropy 反馈列表、统计、测试事件标记和 Issue 投递
  重试页面使用生产数据正常加载。

### 验收结果

- 5 个容器全部 healthy：`console-api`、`model-gateway`、`nginx`、PostgreSQL、Redis。
- `/healthz` 与 `/readyz` 返回 `200`；管理员健康接口返回 `200`，2 条平台渠道均为 healthy。
- 批量渠道检查与单渠道检查均成功，单渠道操作后对应 `last_verified_at` 更新，待关注项降为 0。
- 请求日志 `outcome=errors` 仅返回错误记录，`outcome=success&range=24h` 仅返回成功记录；
  实时刷新开启后 15 秒内更新时间继续推进。
- 桌面与 428px 移动端实测无页面级横向溢出，日志工具栏和表格堆叠布局正常。
- 公网页面引用 `assets/index-y95MC30d.js`、`assets/index-CxhyWVv1.css`、
  `assets/react-vendor-DRx_718J.js` 和 `assets/icon-vendor-BrRNxOs6.js`。

### 自动检查

```text
gofmt                                   PASS
go vet ./...                            PASS
go test ./...                           PASS
go test -race ./internal/gateway ./internal/consoleapi  PASS
npm run build                           PASS
git diff --check                        PASS
OpenAPI YAML parse                      PASS
```

## 2026-12-06 生产发布记录

验证日期：2026-12-06。当时生产入口为 `43.155.236.10`，部署目录为
`/opt/syntropy-model-gateway-api`，Compose 项目为 `syntropy-gateway-api`。生产入口使用
`https://console.gbw3bao.com` 和 `https://api.gbw3bao.com/v1`。

### v11 构建与镜像

- **发布镜像** `syntropy-model-gateway:20261206-admin-v11`
- **构建机** `kalinux_99`，用户 `jacks`，地址 `192.168.1.99`
- **构建目录** `/home/jacks/syntropy-build-admin-v11-20261206`
- **源码归档** `.build/smartpool-admin-v11-source-20261206.tar.gz`，SHA-256 为
  `9f087e7a73c1bc1b2fc3c27c8ad5d4712d93a9f09c6e45609b89860cf00b3f21`
- **构建机镜像 ID** `sha256:94c80b987b3c4bdeb157d35262c23b1bc43350a7ec99312ec6019f5601d3fad1`
- **生产镜像 ID** `sha256:0d68b4644b452a31bdc3d5f5759f79bf83222c4eb4efde5b9e08145be3d00287`
- **镜像创建时间** `2026-12-06T17:42:33.884373214+08:00`
- **镜像归档** `/home/jacks/syntropy-model-gateway-20261206-admin-v11.tar.gz`
- **归档 SHA-256** `75119a017b3f02a937400ddcd5d10302616fedca3d81093a533a4063c40cfb16`
- **归档大小** `116607633` bytes
- **回滚标签** `syntropy-model-gateway:rollback-before-admin-v11`，指向 v10 镜像，创建时间为
  `2026-12-06T17:39:01.376525574+08:00`

构建机和生产机的 Docker 存储驱动不同，镜像 ID 可能不同。部署脚本以归档 SHA-256、镜像标签
和创建时间交叉校验。生产发布前已备份 `.env`、Compose 配置和 PostgreSQL dump，备份目录为
`/opt/syntropy-model-gateway-api/backups/admin-v11-20261206T094458Z`，备份 stamp 为
`20261206T094458Z`。

### 运行状态

| 服务 | 镜像 | 实测状态 |
| --- | --- | --- |
| console-api | `syntropy-model-gateway:20261206-admin-v11` | healthy |
| model-gateway | `syntropy-model-gateway:20261206-admin-v11` | healthy |
| nginx | `nginx:1.27-alpine` | healthy |
| postgres | `postgres:17-alpine` | healthy |
| redis | `redis:7.4-alpine` | healthy |

迁移已应用到 `0007_model_pools.sql`，包含新增的 `0006_feedback.sql`。四个公网健康 URL
`console.gbw3bao.com/healthz`、`console.gbw3bao.com/readyz`、`api.gbw3bao.com/healthz`
和 `api.gbw3bao.com/readyz` 均返回 `200`。未携带访问令牌的 `/v1/models`、反馈提交接口、
反馈管理列表和请求日志接口均返回 `401`。

公网页面引用 `assets/index-rgJLtCPd.js`，SHA-256 为
`c1f63ce2f465496bf8b79790c178bfefcb957c78d6cef33ba79e2b5521312185`。同页
`assets/index-DZ2GlIWH.css` 的 SHA-256 为
`5521dafcd5af424179de25bd326731d45bb6cd9fff6b6ceb14dcdbc611b3af52`。本地构建与公网文件的
两个哈希均一致。v11 将模型卡的渠道数文案统一为“平台渠道”，避免与用户自有上游混淆。

### 多 Provider 与模型池

- 用户通过 `/v1/models` 获取公开模型 ID，公开 ID 保留 Provider 命名空间，例如
  `openai/gpt-5.6-sol`、`deepseek/deepseek-chat`。
- 裸模型 ID 命中多个 Provider 路由时返回 `400 model_ambiguous`，要求客户端显式选择 Provider。
- 同一公开模型绑定多条平台渠道时，首选最高优先级分组，再按组内权重随机分流。
- 优先级范围为 `0..1000`，权重范围为 `1..100`。管理员可在渠道路由弹窗中调整并写入审计。
- 认证失败、模型缺失、限流或 5xx 等可切换错误会自动尝试下一渠道，单次请求最多 3 个候选；
  客户端参数错误与已开始输出的 SSE 不重放。跨 Provider 别名合并和自动禁用渠道尚未实现。

生产管理页当前显示 1 条平台渠道和 96 个平台模型。渠道状态为 P0、W1，Provider 为
`openai`，Base URL 为 `https://hapi.zgci.info/v1`。上游 Key 只保存在服务端加密凭据库。

### 管理端增强

- 用户表增加最近 30 天请求数、错误数、Token、费用和最近请求时间。
- 系统状态增加 24 小时请求量、成功率、Token、费用、平均延迟、活跃渠道和反馈统计。
- 日志中心提供管理员操作与模型请求双 Tab，可搜索并导出当前日志。
- 请求日志只展示用户、模型、状态、Token、费用和耗时等元数据，不保存请求正文。
- CSV 导出覆盖当前筛选结果，单元格执行双引号转义、换行规整和公式前缀防护。
- 用户菜单增加“提交反馈”，反馈表单校验 10 至 4000 字符并附带当前页面地址。
- 管理员反馈中心支持状态统计、关键词搜索、状态筛选、详情查看、状态更新和管理员备注。
- 反馈状态变更与管理操作写入审计日志。

### 浏览器与真实数据验收

- 生产管理员会话读取到 2 个正常账户。Platform Admin 最近 30 天为 34 次请求、77.4 万 Token、
  `$0.2466`，最近请求时间为 `2026/12/6 16:49:03`。
- 管理员操作日志和 34 条模型请求日志均加载真实生产数据。实际点击 CSV 导出后提示
  “请求日志已导出，已导出 34 条记录”。
- 反馈详情在窄屏下完整显示，管理员备注输入和状态控件可操作。短文本提交显示
  “请至少填写 10 个字符，便于我们定位问题”，没有产生新的生产反馈。
- 请求宽度 1438、898、698、430 像素分别实测为 1436、896、696、428 像素。用户反馈、模型与
  渠道、用户、日志中心和系统状态五个页面均无页面级横向溢出。
- 深色主题、反馈详情、请求日志、模型渠道数、统计卡片和用户用量已在内置浏览器中复验。

生产库保留 1 条已解决的发布验收反馈，反馈 ID 为
`fb_01a24ab0-e5c2-7aee-b321-44ed66cff197`。正文为
“【发布验收】管理员反馈中心与请求日志页面已完成生产联调，本条为发布检查记录。”，管理员备注为
“v9 发布验收完成：反馈提交、列表、详情、状态处理和管理员备注均已验证。”。

### 自动检查

```text
gofmt -w cmd internal migrations        PASS
go vet ./...                            PASS
go test ./...                           PASS
go test -race ./...                     PASS
govulncheck ./...                       No vulnerabilities found
npm audit --omit=dev                    found 0 vulnerabilities
npm run typecheck                       PASS
npm run build                           PASS
```

## App 环境部署记录

验证日期：2026-12-06。目标主机为 `app` 连接，`ai.gbw3bao.com` 解析到
`43.163.227.116`。系统为 Ubuntu 26.04，2 vCPU、1.9 GiB 内存，部署后仍有约 28 GiB
可用磁盘。

- 安装并启用 Docker 29.1.3 与 Compose 2.40.3。
- 镜像沿用 `kaLinux` 构建的 `syntropy-model-gateway:20261205-multi-v5`，目标机未执行源码构建。
- Docker 29 的 containerd 镜像存储显示本地 ID 为 `sha256:1e3817c7d2d64fd7a512eb4c5ee7a533b3ccb816e51da4f956a2ea8b9c1032ff`，与构建机的传统存储 ID 不同。两者创建时间一致，发布校验以归档 SHA-256 为准。
- 项目目录为 `/opt/syntropy-model-gateway-app`，Compose 项目为 `syntropy-gateway-app`。
- 镜像覆盖文件保留在仓库 `deploy/app-overlay.yml`，部署目录使用同一内容的 `app-overlay.yml`。
- 固定运行 `nginx`、`console-api`、`model-gateway`、PostgreSQL、Redis 五个容器，全部 healthy。
- 入口只绑定 `127.0.0.1:28088`，不占用现有 `syntropy-update` 的 443 和 Xray 的 4430。
- `schema_migrations` 已应用到 `0004_normalize_discovered_model_ids.sql`。
- 管理员密码登录、概览页和全部主要桌面页面已在内置浏览器通过验收，1440 宽度无横向溢出。
- `/healthz`、`/readyz` 返回 `200`，未携带访问密钥的 `/v1/models` 返回 `401`。
- 管理员首次登录成功后已从运行配置删除 `ADMIN_PASSWORD`，数据库中的密码哈希和会话保持有效。
- 本次 app 环境没有搬迁 GitHub/Google Client Secret，因此控制台暂时关闭两个 OAuth 登录按钮，使用管理员密码登录。
- 从 `app` 主机访问真实 `https://api.openai.com/v1` 已完成网络与 TLS 握手，无效测试 Key 被正确返回为认证失败且没有写入连接。
- 现有 `syntropy-update.service`、`xray.service` 与 OAuth 反向隧道保持运行。

![App 环境管理控制台](assets/app-overview-1440.jpg)

本地访问使用加密 SSH 隧道：

```bash
ssh -N -L 127.0.0.1:28088:127.0.0.1:28088 ubuntu@ai.gbw3bao.com
```

随后访问 `http://127.0.0.1:28088/`。该环境暂未绑定新的公网 HTTPS 域名，公网 DNS
仍指向原生产入口。真实 Provider Key 需要在控制台的“设置 → 高级 → 自有上游”中添加。

## 2026-12-04 公网部署历史记录

验证日期：2026-12-04。公网入口部署在 `101.200.59.91`，部署目录为
`/opt/syntropy-model-gateway-prod`，Compose 项目为 `syntropy-gateway-prod`。
应用镜像为 `syntropy-model-gateway:20261204-10`，镜像 ID 为
`sha256:8a0105efcb7ebb66b14b306f9875a93d953c3d13d24136da6a5cafcb06251bc1`。

### 公网域名与 TLS

| 域名 | 用途 | 实测结果 |
| --- | --- | --- |
| `console.gbw3bao.com` | 控制台 | HTTPS `200`，`/healthz` 与 `/readyz` 均 `200` |
| `api.gbw3bao.com` | 数据面 | HTTPS `200`，`/healthz` 与 `/readyz` 均 `200` |

- 两个 A 记录均解析到 `101.200.59.91`。
- Let's Encrypt SAN 证书覆盖两个域名，到期日为 `2027-03-04`。
- 80 端口对普通请求返回 `301`，跳转到 HTTPS。
- 证书续期使用 webroot `deploy/certbot/www`，续期后的部署 hook 会重新加载 Nginx。
- `certbot renew --cert-name console.gbw3bao.com --dry-run` 已通过。

### 生产容器

| 服务 | 镜像 | 实测状态 |
| --- | --- | --- |
| console-api | `syntropy-model-gateway:20261204-10` | healthy |
| model-gateway | `syntropy-model-gateway:20261204-10` | healthy |
| nginx | `nginx:1.27-alpine` | healthy |
| postgres | `postgres:17-alpine` | healthy |
| redis | `redis:7.4-alpine` | healthy |

Compose 项目固定为 5 个容器。PostgreSQL、Redis、`console-api` 与 `model-gateway`
不发布宿主机端口，公网只由 Nginx 暴露 80 与 443。

### OAuth 公网验收

- `GET /api/v1/public/config` 返回 `github_oauth_enabled: true`、`google_oauth_enabled: true`、两个 signup 标志均为 `true`、`registration_enabled: false`、`email_delivery_enabled: false`、`environment: production`。
- GitHub 与 Google 的 start 端点都返回 `302`，回调地址分别指向 `https://console.gbw3bao.com/api/v1/auth/github/callback` 和 `https://console.gbw3bao.com/api/v1/auth/google/callback`。随机 `state` 使用各自独立的 HttpOnly、Secure、SameSite=Lax Cookie。
- 不带 state 直接访问任一回调均返回 `303 /login?oauth_error=oauth_state_invalid`。
- 使用生产 GitHub 账号完成真实授权，随后进入 `/app/overview`。
- 使用生产 Google 账号完成账号选择、权限确认和 ID Token 校验，同样进入 `/app/overview`。Google Auth Platform 应用已从测试状态发布为正式状态。
- 两个 Provider 落到同一管理员 `jacks001314@gmail.com`。数据库中保持 1 个用户、1 个租户、2 条外部身份（`github` 1 条、`google` 1 条），未创建重复账号。
- OAuth 自动建号路径由单元测试覆盖；新用户直接得到已验证邮箱和 active 状态，不产生验证邮件。

### 接口与浏览器验收

- `https://console.gbw3bao.com/` 返回 `200`，控制台主机不开放 `/v1`。
- `https://console.gbw3bao.com/privacy.html` 与 `/terms.html` 返回 `200`，登录页法律文案可点击。
- `https://api.gbw3bao.com/v1/models` 未携带访问密钥时返回 `401 invalid_api_key`。
- 公开配置返回 `registration_enabled: false`，直接 POST `/api/v1/auth/register` 返回 `403 registration_disabled`。
- 登录页默认显示 GitHub、Google 双按钮和管理员密码折叠入口，不显示邮件注册或找回密码。
- 1440、1280、1024 三个桌面视口均无横向溢出，双栏登录布局与双 OAuth 按钮保持可用。
- 管理员密码入口可以展开；`email_delivery_enabled=false` 时不会展示找回密码。
- 真实 Provider 连接、访问密钥、模型请求与 SSE 回归继续保留在 mock/测试环境；公网数据库当前只保留 1 个平台管理员、1 个租户与 2 条 OAuth 身份。

### 部署期间修复

- overlay 镜像最初保留了构建机上的 `0666` 权限，容器以退出码 `126` 报 `exec /app/console-api: Permission denied`。Dockerfile 与 overlay 均显式执行 `chmod 0755`，后续镜像健康检查通过。
- 北京生产主机到 `github.com` token 端点超时，但 `api.github.com` 正常。最终改为单一 SSH 出口隧道承载四个固定 OAuth 主机，避免硬编码 GitHub IP。
- 应用容器内的 `127.0.0.1` 不指向宿主机，首轮 Google 登录返回 `connection refused`。隧道改为绑定 Docker 网关 `172.17.0.1`，应用使用该私网地址后登录成功。
- 生产环境曾因强制 SMTP 只能运行在 staging。认证配置现在允许 `EMAIL_MODE=log`，邮件仅在显式启用时参与注册和密码恢复。
- 每次应用镜像切换均先备份 `.env` 和 PostgreSQL，再按 `console-api`、`model-gateway` 顺序逐服务替换并等待 healthy。

### 运行状态

当前 `.env` 使用 `APP_ENV=production`、`EMAIL_MODE=log`，五个容器全部 healthy。公开邮箱注册关闭，GitHub 与 Google OAuth 自动注册开启，管理员密码仅作为备用入口。平台管理员邮箱为 `jacks001314@gmail.com`。真实 OpenAI 或 DeepSeek Provider Key 应由用户登录后自行绑定。

GitHub 与 Google Client Secret、SMTP 密码和所有应用加密密钥只保存在服务器 `.env` 或受控凭据文件，不进入镜像、Git、日志或文档归档。OAuth 出口隧道由 `syntropy-oauth-egress-tunnel.service` 启动并启用开机自启，掉线后由 systemd 自动重连。

## 2026-12-11 公开站点与登录下载生产发布

验证日期：2026-12-11。生产入口 `https://console.gbw3bao.com`，部署目录
`/opt/syntropy-model-gateway-api`，Compose 项目 `syntropy-gateway-api`。

### 发布产物

- **源码提交** `4bbcb63`，分支 `codex/production-public-release`。
- **发布镜像** `syntropy-model-gateway:20261211-public-release-console-v5`
- **构建主机** `VM-0-2-ubuntu`；本次仅构建控制台发布镜像。
- **构建机镜像 ID** `sha256:1d621de405d83dc14e7b5dd8fc3e70435c31b5b29d891c8778708e4af4cacde8`
- **镜像创建时间** `2026-12-11T10:13:39.310668644+08:00`
- **回滚标签** `syntropy-model-gateway:rollback-before-public-release-console-v5-20261211T021358Z`
- **Compose 备份** `backups/docker-compose.api-public-release-console-v5-20261211T021358Z.yml`
  与 `backups/docker-compose.public-release-public-release-console-v5-20261211T021358Z.yml`
- **数据库备份** `backups/postgres-public-release-console-v5-20261211T021358Z.sql.gz`
- **环境文件备份** `backups/env-public-release-console-v5-20261211T021358Z`

### 发布内容

- 产品首页、登录/认证流程和下载页统一使用 Syntropy 品牌与中性色设计；公开页面不再出现
  Codex 文案，首屏使用真实 Syntropy Desktop 深色新会话界面。设置页截图没有用于公开页面
  或登录页。
- 首页、登录页、下载页和安装指南覆盖 320px 至桌面宽度；1440、390、320 视口均无横向溢出。
- 下载页要求登录后访问，匿名入口转到 `/login?return_to=%2Fdownload`；密码登录会回到下载页，
  GitHub、Google 与蓝信 OAuth 会通过服务端 `return_to` Cookie 回到下载页。
- `/api/v1/public/release` 改为要求有效会话，未登录请求返回 `401 authentication_required`。

### 验收结果

- 部署后 `console-api` 使用新镜像且 healthy；model-gateway、nginx、PostgreSQL、Redis 保持
  healthy，未替换模型网关镜像。
- `/`、`/login`、`/download` 返回 `200`；首页标题为 `Syntropy · Agent Workspace`，引用
  `assets/index-b8GuJXQm.js`，真实工作区图片返回 `image/jpeg`。
- 线上浏览器检查首页、登录页和下载门槛均无 Codex 可见文案；OAuth start 返回 `302`，并设置
  `syntropy_oauth_return_to=/download`。
- 自动检查：`go test -count=1 ./...`、`go vet ./...`、`npm run typecheck`、
  `npm run build`、`git diff --check` 均通过。

## 2026-12-10 公开站点与分发验签 staging 验证

验证日期：2026-12-10。构建机 `kaLinux`（`jacks@www.gbw3bao.com:2222`），staging Compose
项目 `syntropy-gateway-staging`，部署目录 `/home/jacks/syntropy-build-multi`，入口只绑定构建机
`127.0.0.1:18088`。该目录 `.env` 的 `PUBLIC_PORT=28088` 会与既有
`syntropy-gateway-multi-test` 冲突，启动时必须用 `PUBLIC_PORT=18088` 覆盖。

### 发布产物

- **镜像源码** 分支 `codex/ui-onboarding-release`，提交 `39442e8`。
- **源码归档** `.build/smartpool-1348-r2.tar.gz`，SHA-256 为
  `f120d4659504bde0fadaf7a8316fe7f23e29bddef5ce37b2040bfff9a2a1bc8b`。
- **发布镜像** `syntropy-model-gateway:20261210-onboarding-1348-r2`，构建机镜像 ID 为
  `sha256:c819823bab4f348d36ad7294ae3b23a3d559ec3810d64e496811d254516f7492`，创建时间
  `2026-12-10T15:46:12.720302387+08:00`。
- **回滚镜像** 首轮 staging 镜像 `syntropy-model-gateway:20261210-onboarding-1348`
  （ID `sha256:9cc2c7812b5eb984007b600ffe4542582679ce9764d81ded655163e5624864a5`）保留。
- **前端产物** `assets/index-CQo8etcB.js` SHA-256
  `14e501a76875d42c04329413850ac954a1621e7209c6a1f8d145d524f4c33966`；
  `assets/index-bfZ-q3m9.css` SHA-256
  `605310edb6ad5f5233df0311a20daa8b1c4d0a538386f7699ff5623927fd24dd`。

### 验收结果

- `go test -count=1 ./...`、`go vet ./...` 和前端 `npm run typecheck` 均通过；Docker 构建内
  `npm run build` 通过。
- staging 的 nginx、console-api、model-gateway、postgres、redis 全部 healthy；既有
  mock-provider 保持 healthy。
- `/`、`/download`、`/models`、`/guide/install` 均返回 `200`，首页引用新前端包。
- `/api/v1/public/release` 返回 `200`，读取并验签外部分发 feed，返回正式版本 `0.5.39`、渠道
  `stable` 和 Windows x64、macOS ARM64 两个安装包。
- `/api/v1/public/models` 返回 `200` 和空列表；staging 当前没有配置公开模型。
- 首页在 1264px 视口下 `scrollWidth` 与 `clientWidth` 均为 1249px，无横向滚动条；修复了
  装饰性伪元素超出视口导致的横向溢出。
- 验签单元测试覆盖有效 feed、被篡改签名和过期 feed，均通过。

本次只替换 staging，未变更生产容器、生产域名或生产 `.env`。

## 历史 Staging 验证记录

验收日期：2026-12-04。部署目录为 `/opt/syntropy-model-gateway-staging`，Compose 项目为
`syntropy-gateway-staging`，入口只绑定远端 `127.0.0.1:18088`。

### 容器状态

| 服务 | 镜像 | 实测状态 |
| --- | --- | --- |
| console-api | 本地构建 `syntropy-gateway-staging-console-api` | healthy |
| model-gateway | 本地构建 `syntropy-gateway-staging-model-gateway` | healthy |
| mock-provider | 本地构建 `syntropy-gateway-staging-mock-provider` | healthy |
| postgres | `postgres:17-alpine` | healthy |
| redis | `redis:7.4-alpine` | healthy |
| nginx | `nginx:1.27-alpine` | healthy |

### 网络与进程隔离

- Compose 只发布 Nginx 的 `8080/tcp`，宿主机映射为 `127.0.0.1:18088`。
- PostgreSQL、Redis、`console-api`、`model-gateway` 和 `mock-provider` 均未发布宿主机端口。
- `console-api`、`model-gateway` 和 `mock-provider` 使用 `syntropy` 非 root 用户运行。
- 全部六个服务启用 `no-new-privileges:true`。
- 浏览器通过 SSH 隧道访问 staging，公网主机没有直接暴露网关端口。

### 接口与浏览器验收

- `GET /healthz` 返回 `200 {"status":"ok"}`。
- `GET /readyz` 返回 `200 {"status":"ready"}`，覆盖 PostgreSQL、Redis 和 Bifrost Core readiness。
- 未携带访问密钥请求 `GET /v1/models` 返回 `401`。
- 已验证 OpenAI 与 DeepSeek mock 连接、`/v1/models`、非流式 `/v1/responses` 和 SSE。
- 已验证访问密钥创建、一次性展示、撤销后立即 `401 access_key_revoked`。
- 已验证管理员健康页、用户页、模型启停、审计日志和日志导出入口。
- 已验证用量页的 Provider、Token、费用和 P95 聚合，并完成 CSV 导出入口验收。
- 已验证设置页、修改显示名称、退出登录和重新登录。
- 已验收浅色与深色主题，浏览器桌面视口宽度为 1438px。

### 自动检查

```text
go vet ./...                         PASS
go test -race ./...                  PASS
npm run typecheck                    PASS
npm run build                        PASS
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
No vulnerabilities found.
```

### 部署期间修复

- Nginx 配置改为挂载到 `/etc/nginx/nginx.conf`，修复错误的 `conf.d/default.conf` 挂载导致的重启循环。
- PostgreSQL 用量汇总将平均延迟显式取整为 `bigint`，修复小数扫描导致的概览接口 `500`。
- 前端路由判断改为按 pathname 匹配，修复邮箱验证后 `/login?verified=1` 被误判为未知页面。
- 普通用户侧栏不再渲染空的管理分组，直接访问 `/admin/*` 会重定向到概览。

### 上线前剩余事项

当前 staging 使用 mock Provider、开发模式邮件和 loopback 入口，只能用于验收。正式公网部署还需域名、
TLS 终止或负载均衡、生产 SMTP、`COOKIE_SECURE=true`、`APP_ENV=production`、
`EXPOSE_DEV_EMAIL_TOKENS=false` `ALLOW_PRIVATE_PROVIDER_URLS=false`。真实 Provider Key 应
由用户在生产控制台自行绑定。
