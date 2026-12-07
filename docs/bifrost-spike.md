# Bifrost Core 集成验证记录

- 日期：2026-12-04
- Bifrost Core：`v1.18.0`
- Go：`1.27.4`
- 许可证：Apache-2.0
- 代码位置：`internal/providerengine/bifrostengine`
- 契约测试：`internal/providerengine/bifrostengine/engine_test.go`

## 结论

网关采用 Bifrost Core 作为进程内 Provider 适配器。公网只暴露
Syntropy 自己的控制面和 `/v1` 数据面，不部署或暴露 Bifrost Dashboard、
管理 API 或独立运行时。

验证通过的能力：

- 请求级 Direct Key 可以在不注册全局 Provider Key 池的情况下调用上游。
- OpenAI Responses 非流式与 SSE 流式调用可用。
- DeepSeek Responses 请求会转换为 Chat Completions 请求。
- DeepSeek Chat Completions SSE 可以转换为 Responses SSE。
- 上游 401、403、429、5xx、超时和客户端取消可以归一化为稳定的网关错误。
- Provider usage 可以转换为输入、缓存输入和输出 Token。
- Responses 工具定义可以透传，函数调用结果可以返回客户端。
- Bifrost 内部字段不会出现在客户端响应或流事件中。
- `store` 会被强制设置为 `false`，不依赖 OpenAI 的服务端响应存储。

## 关键实现约束

### Provider 根地址

Bifrost 的 `NetworkConfig.BaseURL` 必须接收 Provider 根地址。配置值
`https://api.openai.com/v1` 在创建 Bifrost client 前会转换为
`https://api.openai.com`。

OpenAI 适配器随后请求 `/v1/responses` 和 `/v1/models`。DeepSeek 适配器
请求根路径 `/chat/completions`。mock Provider 同时提供以下路由：

```text
GET  /v1/models
POST /v1/responses
POST /v1/chat/completions
GET  /models
POST /chat/completions
```

### 请求级 Key

每次请求都会创建独立的 `BifrostContext`，并通过
`schemas.BifrostContextKeyDirectKey` 传入加密库中解出的 Provider Key。
Key 不会进入 Bifrost 全局配置、数据库、日志或客户端响应。

### Client 缓存

Bifrost client 按 `provider + normalized base URL` 缓存，使用互斥锁保护，
上限为 256。默认 OpenAI 和 DeepSeek client 在启动时初始化。关闭后 readiness
会立即失败。

### 响应清洗

非流式响应会清除 `ExtraFields`、`ProviderExtraFields`、
`InputTransformations`、`Diagnostics`、`SafeguardResults` 和 `Container`。
流式事件对嵌套响应执行同样的清洗，并将模型 ID 改写回公共模型 ID。

### Provider 错误映射

| 上游结果 | 网关 HTTP | 网关错误码 |
| --- | --- | --- |
| 400 或 422 | 400 | `invalid_request` |
| 401 或 403 | 424 | `provider_auth_failed` |
| 404 | 404 | `model_not_found` |
| 429 | 429 | `provider_rate_limited` |
| 5xx | 502 | `provider_unavailable` |
| 超时 | 504 | `gateway_timeout` |
| 客户端取消 | 499 | `client_canceled` |

## 验证命令

```powershell
go test ./internal/providerengine/bifrostengine -count=1 -v
go test -race ./...
```

## 仍需在真实账号上验收的项目

- OpenAI 和 DeepSeek 真实 Key 的模型目录与 Responses 调用。
- 推理模型的长流、工具调用和复杂多模态输入。
- 长时间流的 Provider 空闲超时。
- 真实 Provider 的 usage 字段和价格版本核对。

这些项目需要账号持有人通过控制台自行绑定 Key。测试过程中没有读取、打印或
记录真实 Provider Key。



