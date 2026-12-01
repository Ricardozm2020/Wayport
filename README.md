# Wayport

**One gateway for every agent in your company.**

English | [简体中文](README.zh-CN.md)

[![CI](https://github.com/Ricardozm2020/wayport/actions/workflows/ci.yml/badge.svg)](https://github.com/Ricardozm2020/wayport/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

> Status: early. The Dify and HTTP/SSE adapters, the OpenAI-compatible and REST APIs, API keys, usage stats and a read-only admin UI work; A2A calls and persistence are next.

Teams end up with agents everywhere: a few Dify apps, an in-house agent engine, a service built on some agent SDK. Every one has its own API, auth and session model, and nobody can tell which ones are actually used.

Wayport sits in front of them. You register each agent once as a **capability**, and every developer calls all of them the same way, with one key, while you get one place to see who calls what, how often and how well.

```
        apps / services / other agents
                     │
   OpenAI-compatible │ REST │ A2A (agent cards)
                     ▼
 ┌──────────────────────────────────────────┐
 │                 Wayport                  │
 │ catalog · API keys · quotas · usage stats│
 └──────────────────────────────────────────┘
          │            │              │
        Dify       HTTP / SSE        A2A
   (chat, agent,  (in-house agent  (agents that
    workflow)      engines)         speak A2A)
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/ui-overview-dark.png">
  <img alt="Wayport admin UI: calls over time, most used capabilities, top consumers and unused capabilities" src="docs/images/ui-overview-light.png">
</picture>

## Why not a model gateway?

LLM gateways (LiteLLM, New API, Higress, ...) route **models**. You can disguise a Dify app as a "model", but agents are not models: they keep conversations, take structured inputs, run long tasks and return files and structured outputs. Wayport treats agents as agents.

MCP / agent gateways such as agentgateway proxy agents that **already** speak MCP or A2A. Wayport adapts the ones that don't (yet), and can sit behind such a gateway.

## Quick start

See it with mock agents and a week of sample traffic, no config needed:

```bash
go run github.com/Ricardozm2020/wayport/cmd/wayport@latest -demo
# open http://localhost:8080/ui/ and sign in with: demo-admin
```

Run it with your own agents:

```bash
git clone https://github.com/Ricardozm2020/wayport && cd wayport
export WAYPORT_DEMO_KEY=demo WAYPORT_ADMIN_KEY=admin
make run   # uses examples/wayport.yaml
```

List what you can call:

```bash
curl localhost:8080/v1/capabilities -H "Authorization: Bearer demo"
```

Call a capability with any OpenAI SDK (`model` is the capability id):

```python
from openai import OpenAI
client = OpenAI(base_url="http://localhost:8080/v1", api_key="demo")
reply = client.chat.completions.create(
    model="contract-review",
    messages=[{"role": "user", "content": "Review this NDA: ..."}],
)
```

Or use the native REST API for structured inputs and streaming:

```bash
curl -N localhost:8080/v1/capabilities/weekly-report/invoke \
  -H "Authorization: Bearer demo" \
  -d '{"inputs": {"region": "APAC"}, "stream": true}'
```

See usage (admin key):

```bash
curl "localhost:8080/admin/usage?since=24h" -H "Authorization: Bearer admin"
```

## Northbound APIs

| API | Endpoint | Notes |
|---|---|---|
| OpenAI-compatible | `POST /v1/chat/completions`, `GET /v1/models` | `model` = capability id; streaming supported; conversation id in `X-Wayport-Session` |
| Native REST | `GET /v1/capabilities[/{id}]`, `POST /v1/capabilities/{id}/invoke` | `messages`, structured `inputs`, `session_id`, `stream` |
| A2A | `GET /a2a/{id}/.well-known/agent-card.json` | agent cards now; `message/send` and `message/stream` planned |
| Admin | `GET /admin/usage`, `/admin/usage/timeseries`, `/admin/capabilities`, `/admin/consumers`, `/admin/calls` | calls, error rate, latency and tokens per capability and per consumer |
| Admin UI | `/ui/` | overview, capability catalog, consumers, recent calls; English and Chinese, light and dark |

## Adapters

| Adapter | Status | Covers |
|---|---|---|
| `dify` | ✅ | Dify chat, agent, chatflow, completion and workflow apps (blocking and streaming) |
| `http-sse` | ✅ | Any in-house agent with a JSON HTTP API, optional SSE streaming, configured by field mapping (no code) |
| `a2a` | 🚧 | Agents that speak A2A |
| Coze, FastGPT, LangGraph, ACP | planned | |

Writing an adapter means implementing one Go interface (`internal/adapter`). See [docs/architecture.md](docs/architecture.md).

## Roadmap

- [x] Capability catalog from YAML
- [x] Dify and HTTP/SSE adapters
- [x] OpenAI-compatible and REST APIs, streaming
- [x] Consumer API keys, per-capability access, rate limits
- [x] Usage stats per capability and consumer
- [ ] A2A adapter and A2A task endpoint
- [ ] SQLite / Postgres persistence, gateway-side session mapping
- [x] Admin web UI (read-only: overview, catalog, consumers, recent calls)
- [ ] Editing capabilities and keys in the UI
- [ ] OpenTelemetry traces, MCP exposure, async tasks
- [ ] More adapters: Coze, FastGPT, LangGraph Platform, ACP

## Development

```bash
make test        # Go tests
make web         # build the admin UI into internal/webui/dist (Node 22 + pnpm)
cd web && pnpm dev   # UI dev server on :5173, proxying to a gateway on :8080
```

## License

[Apache-2.0](LICENSE)
