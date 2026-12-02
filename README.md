<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/banner-dark.png">
  <img alt="Wayport: one gateway for every agent in your company" src="docs/images/banner-light.png">
</picture>

<div align="center">
  <p>
    <strong>English</strong> · <a href="README.zh-CN.md">简体中文</a>
  </p>
  <p>
    <a href="https://github.com/Ricardozm2020/Wayport/actions/workflows/ci.yml"><img src="https://github.com/Ricardozm2020/Wayport/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="Apache-2.0"></a>
    <img src="https://img.shields.io/badge/go-1.24-00ADD8?logo=go&logoColor=white" alt="Go 1.24">
    <img src="https://img.shields.io/badge/single%20binary-UI%20included-257de0" alt="Single binary, UI included">
    <img src="https://img.shields.io/badge/status-early%20preview-orange" alt="Early preview">
  </p>
</div>

# Wayport

**Wayport** is an open-source **agent capability gateway**. Teams end up with agents everywhere: a few Dify apps, an in-house agent engine, a service built on some agent SDK, each with its own API, auth and session model. Wayport puts one front door on all of them. Register each agent once as a **capability**; developers call every capability the same way with one key, and you get one place to see who calls what, how often and how well.

> [!NOTE]
> Wayport is at an early stage. The Dify and HTTP/SSE adapters, the OpenAI-compatible and REST APIs, API keys, usage stats and an admin UI with protocol tests work today. A2A calls and persistence are next. Star the repo to follow along, or open an issue to share ideas.

## 💡 Why Wayport

- 🔌 **One API for every agent**: call any capability through an OpenAI-compatible endpoint (`model` = capability id) or the native REST API with structured inputs. A2A agent cards support discovery. Existing OpenAI SDK code works unchanged.
- 🧩 **Adapters, not rewrites**: Dify chat, agent and workflow apps work out of the box. In-house agents that speak JSON over HTTP, with or without SSE streaming, plug in through field mapping in the config file, no code needed.
- 📚 **A capability catalog**: every agent has a name, owner, tags and input schema, and gets an A2A agent card, so people and other agents can find out what is available.
- 🔑 **Keys and quotas per consumer**: each app or team gets its own key, an allow list of capabilities and a rate limit. Keys are stored as hashes, and capabilities a consumer may not call simply don't exist for it.
- 📊 **Know what is used**: calls, error rate, latency and tokens per capability and per consumer, rankings of the most used capabilities, and a list of the ones nobody calls.
- 📦 **One binary**: written in Go, with the admin UI embedded. Run the binary or the Docker image, and nothing else is needed.

## 🖼️ Preview

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/ui-overview-dark.png">
    <img src="docs/images/ui-overview-light.png" alt="Wayport admin UI overview: calls over time, most used capabilities, top consumers and unused capabilities" width="900">
  </picture>
</p>
<p align="center"><sub>The admin UI in demo mode with sample traffic. It also has a capability catalog, a consumer list and a live call log, in English and Chinese, light and dark.</sub></p>

## 🚀 Quick start

See it with mock agents and a week of sample traffic, no config needed:

```bash
go run github.com/Ricardozm2020/wayport/cmd/wayport@latest -demo
# open http://localhost:8080/ui/ and sign in with: demo-admin
```

Run it with your own agents:

```bash
git clone https://github.com/Ricardozm2020/Wayport && cd Wayport
cp examples/wayport.yaml wayport.yaml      # describe your agents and consumers
export WAYPORT_DEMO_KEY=demo WAYPORT_ADMIN_KEY=admin
make build && ./bin/wayport -config wayport.yaml
```

Sign in at `/ui/` and open **Protocol tests**, or select **Test** next to a capability. Enter a Wayport consumer key, pick a protocol and operation, then select **Send request**. The OpenAI model list, REST capability details and the A2A Agent Card are served locally. Dify operations contact the configured upstream. Set `inputs` for apps with structured parameters. OpenAI SDK clients can pass these using `extra_body={"inputs": ...}`. Select **Stream response (SSE)** to watch events arrive.

To exercise chat, workflows and streaming in isolation, run `python3 scripts/playground_lab.py --binary ./bin/wayport` from the repository root. This starts a separate local Wayport and a synthetic Dify server. It prints the UI URL and paths to two temporary key files. Press Ctrl+C to stop.

A capability in the config looks like this:

```yaml
capabilities:
  - id: contract-review
    name: Contract review
    description: Reviews a contract and lists risky clauses.
    owner: legal-tech
    adapter: dify
    endpoint: http://dify.internal/v1
    options:
      api_key_env: DIFY_CONTRACT_APP_KEY
```

Call it with any OpenAI SDK:

```python
from openai import OpenAI

client = OpenAI(base_url="http://localhost:8080/v1", api_key="demo")
reply = client.chat.completions.create(
    model="contract-review",
    messages=[{"role": "user", "content": "Review this NDA: ..."}],
)
```

Or use the REST API for structured inputs and streaming:

```bash
curl -N localhost:8080/v1/capabilities/weekly-report/invoke \
  -H "Authorization: Bearer demo" \
  -d '{"inputs": {"region": "APAC"}, "stream": true}'
```

## 🧭 How it works

```mermaid
flowchart LR
  subgraph callers [Callers]
    A[Apps]
    S[Services]
    O[Other agents]
  end
  subgraph wp [Wayport]
    N["OpenAI-compatible · REST · A2A"]
    K["Keys · access · rate limits"]
    C[Capability catalog]
    U[Usage records]
    N --> K --> C
    K -.-> U
  end
  subgraph agents [Agents]
    D[Dify apps]
    H[In-house engines<br/>HTTP / SSE]
    X[A2A agents]
  end
  A & S & O --> N
  C --> D & H & X
```

Every call is authenticated, checked against the consumer's allow list and rate limit, translated by the capability's adapter, and recorded, whether it succeeds or fails. See [docs/architecture.md](docs/architecture.md) for details and how to write an adapter.

### Northbound APIs

Existing Dify Service API clients can migrate one app at a time by changing their base URL to `/dify/{capability}/v1` and using a Wayport consumer key. The native entry point forwards chat, workflow runs, app information and parameters, message history, suggested questions and chat cancellation. [Linux deployment and acceptance guide (Chinese)](docs/zh-CN/dify-release.md).

| API | Endpoint | Notes |
|---|---|---|
| OpenAI-compatible | `POST /v1/chat/completions`, `GET /v1/models` | `model` = capability id; streaming supported; conversation id in the `X-Wayport-Session` header |
| Native REST | `GET /v1/capabilities[/{id}]`, `POST /v1/capabilities/{id}/invoke` | `messages`, structured `inputs`, `session_id`, `stream` |
| A2A | `GET /a2a/{id}/.well-known/agent-card.json` | agent cards today; `message/send` and `message/stream` planned |
| Admin | `/admin/usage`, `/admin/usage/timeseries`, `/admin/capabilities`, `/admin/consumers`, `/admin/calls` | needs the admin key |
| Admin UI | `/ui/` | overview, capability catalog, protocol tests, consumers, recent calls |

### Adapters

| Adapter | Status | Covers |
|---|---|---|
| `dify` | ✅ | Dify chat, agent, chatflow, completion and workflow apps, blocking and streaming |
| `http-sse` | ✅ | Any in-house agent with a JSON HTTP API, optional SSE streaming, configured by field mapping |
| `a2a` | 🚧 | Agents that speak A2A |
| Coze, FastGPT, LangGraph, ACP | planned | |

## 🤔 Wayport and other gateways

- **LLM gateways** such as LiteLLM, New API or Higress route **models**. You can disguise a Dify app as a "model", but agents are not models: they keep conversations, take structured inputs, run long tasks and return files and structured outputs. Wayport treats agents as agents, and does not route models. If your agents need a model gateway, run one next to Wayport.
- **MCP and agent gateways** such as agentgateway proxy agents that **already** speak MCP with A2A discovery through agent cards. Wayport adapts the ones that don't yet, and can sit behind such a gateway.

## 🗺️ Roadmap

- [x] Capability catalog from YAML
- [x] Dify and HTTP/SSE adapters
- [x] OpenAI-compatible and REST APIs, streaming
- [x] Consumer API keys, per-capability access, rate limits
- [x] Usage stats per capability and per consumer
- [x] Admin web UI, protocol tests and demo mode
- [ ] A2A adapter and A2A task endpoint
- [ ] SQLite / Postgres persistence and gateway-side session mapping
- [ ] Editing capabilities and keys in the UI
- [ ] OpenTelemetry traces, MCP exposure, async tasks
- [ ] More adapters: Coze, FastGPT, LangGraph Platform, ACP

## 🛠️ Development

```bash
make test             # Go tests (with -race)
make web              # build the admin UI into internal/webui/dist (Node 22 + pnpm)
make demo             # build and run in demo mode
cd web && pnpm dev    # UI dev server on :5173, proxying to a gateway on :8080
```

The built UI in `internal/webui/dist` is committed so that `go install` gives you a working UI; CI checks that it matches the source. Contributions are welcome, especially new adapters: see [CONTRIBUTING.md](CONTRIBUTING.md).

## 📄 License

[Apache-2.0](LICENSE)
