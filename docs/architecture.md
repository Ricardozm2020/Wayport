# Architecture

English | [简体中文](zh-CN/architecture.md)

Wayport has three layers.

1. **Northbound APIs** (`internal/server`) turn a caller's request into one normalized `adapter.Request`:
   - `openai.go`: `POST /v1/chat/completions`, `GET /v1/models`
   - `server.go`: native REST (`/v1/capabilities/...`) and the admin API
   - `a2a.go`: A2A agent cards (task endpoint planned)
2. **Core** shared by every API:
   - `internal/catalog`: the capabilities (id, description, tags, owner, input schema, adapter, endpoint)
   - `internal/keys`: consumers, hashed API keys, per-capability access, per-minute rate limits
   - `internal/usage`: one record per call, aggregated per capability and per consumer
3. **Southbound adapters** (`internal/adapter/...`), one per kind of agent.

## Request flow

```
caller ─▶ northbound handler ─▶ keys.Authorize ─▶ catalog.Get
       ─▶ adapter.Invoke / Stream ─▶ upstream agent
       ─▶ usage.Add (always, success or failure)
```

## Writing an adapter

```go
type Adapter interface {
    Name() string
    Invoke(ctx context.Context, cp catalog.Capability, req Request) (*Response, error)
    Stream(ctx context.Context, cp catalog.Capability, req Request) (<-chan Chunk, error)
}
```

- Read adapter settings from `cp.Options` and document them in the package comment.
- Map `req.SessionID` to the upstream's conversation id and return the upstream id in `Response.UpstreamSessionID`.
- Report token usage when the upstream exposes it.
- If the upstream cannot stream, return `adapter.StreamFromInvoke(...)`.
- Use `adapter.Send` in streaming goroutines so a disconnected caller never leaks a goroutine.
- Return `adapter.ErrNotImplemented` for unfinished features; the API maps it to HTTP 501.
- Test against an `httptest.Server` that mimics the upstream.

Register it in `cmd/wayport/main.go`.

## Design choices

- **Go, single binary.** A gateway is data-plane infrastructure; operators expect low memory, high concurrency and easy deployment.
- **No model routing.** Put LiteLLM or any OpenAI-compatible gateway next to Wayport if your agents need it.
- **Hide what you can't call.** A consumer gets 404, not 403, for capabilities outside its allow list.
