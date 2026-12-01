# 架构

[English](../architecture.md) | 简体中文

Wayport 分三层。

1. **对外接口**（`internal/server`）：把调用方的请求统一转换成 `adapter.Request`。
   - `openai.go`：`POST /v1/chat/completions`、`GET /v1/models`
   - `server.go`：原生 REST（`/v1/capabilities/...`）和管理接口
   - `a2a.go`：A2A Agent Card（任务接口计划中）
2. **核心**，所有接口共用：
   - `internal/catalog`：能力目录（ID、描述、标签、负责人、输入 schema、适配器、上游地址）
   - `internal/keys`：调用方、哈希后的 API Key、按能力授权、每分钟限流
   - `internal/usage`：每次调用一条记录，按能力和调用方汇总
3. **对内适配器**（`internal/adapter/...`），每种 Agent 一个。

## 请求流程

```
调用方 ─▶ 对外接口 ─▶ keys.Authorize ─▶ catalog.Get
      ─▶ adapter.Invoke / Stream ─▶ 上游 Agent
      ─▶ usage.Add（无论成功失败都记录）
```

## 编写适配器

```go
type Adapter interface {
    Name() string
    Invoke(ctx context.Context, cp catalog.Capability, req Request) (*Response, error)
    Stream(ctx context.Context, cp catalog.Capability, req Request) (<-chan Chunk, error)
}
```

- 适配器配置从 `cp.Options` 读取，并在包注释里写清楚。
- 把 `req.SessionID` 映射到上游的会话 ID，并通过 `Response.UpstreamSessionID` 返回上游 ID。
- 上游提供 token 用量时要上报。
- 上游不支持流式时，返回 `adapter.StreamFromInvoke(...)`。
- 流式 goroutine 里用 `adapter.Send`，调用方断开时不会泄漏 goroutine。
- 未完成的功能返回 `adapter.ErrNotImplemented`，接口会映射成 HTTP 501。
- 用模拟上游的 `httptest.Server` 写测试。

最后在 `cmd/wayport/main.go` 里注册。

## 设计取舍

- **Go，单个二进制。** 网关是数据面基础设施，运维期待低内存、高并发、易部署。
- **不做模型路由。** 如果你的 Agent 需要，在旁边放 LiteLLM 或任意 OpenAI 兼容网关即可。
- **看不到的就当不存在。** 调用方访问授权范围外的能力时返回 404，而不是 403。
