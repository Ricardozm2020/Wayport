# Wayport

**公司里所有 Agent 的统一出口。**

[English](README.md) | 简体中文

> 状态：早期。Dify 和 HTTP/SSE 适配器、OpenAI 兼容接口和 REST 接口、API Key、用量统计和只读管理界面已经可用；A2A 调用和持久化是下一步。

一个团队里，Agent 往往到处都是：几个 Dify 应用、一套自研的智能体引擎、一个用某个 Agent SDK 写的服务。每个都有自己的接口、鉴权和会话方式，也没人说得清哪些真的有人在用。

Wayport 挡在它们前面。每个 Agent 只需登记一次，成为一项**能力**；开发者用同一把 Key、同一种方式调用所有能力；管理者在一个地方看到谁在调用什么、调用多少、效果如何。

```
         应用 / 服务 / 其他 Agent
                     │
       OpenAI 兼容 │ REST │ A2A（Agent Card）
                     ▼
 ┌──────────────────────────────────────────┐
 │                 Wayport                  │
 │   能力目录 · API Key · 配额 · 用量统计   │
 └──────────────────────────────────────────┘
          │            │              │
        Dify       HTTP / SSE        A2A
   （对话、Agent、  （自研智能体     （已支持 A2A
     工作流）        引擎）           的 Agent）
```

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/ui-overview-dark-zh.png">
  <img alt="Wayport 管理界面：调用趋势、最常用的能力、调用最多的应用、无人调用的能力" src="docs/images/ui-overview-light-zh.png">
</picture>

## 为什么不用模型网关？

LiteLLM、New API、Higress 这类网关路由的是**模型**。你可以把 Dify 应用伪装成一个“模型”，但 Agent 不是模型：它有会话、要结构化输入、会跑长任务、会返回文件和结构化结果。Wayport 把 Agent 当 Agent 对待。

agentgateway 这类 MCP / Agent 网关代理的是**已经**支持 MCP 或 A2A 的 Agent。Wayport 负责适配那些还不支持的，也可以放在这类网关后面。

## 快速开始

不用任何配置，用模拟 Agent 和一周的示例流量先看看效果：

```bash
go run github.com/Ricardozm2020/wayport/cmd/wayport@latest -demo
# 打开 http://localhost:8080/ui/ ，管理员密钥填 demo-admin
```

接入你自己的 Agent：

```bash
git clone https://github.com/Ricardozm2020/wayport && cd wayport
export WAYPORT_DEMO_KEY=demo WAYPORT_ADMIN_KEY=admin
make run   # 使用 examples/wayport.yaml
```

查看可调用的能力：

```bash
curl localhost:8080/v1/capabilities -H "Authorization: Bearer demo"
```

用任何 OpenAI SDK 调用（`model` 填能力 ID）：

```python
from openai import OpenAI
client = OpenAI(base_url="http://localhost:8080/v1", api_key="demo")
reply = client.chat.completions.create(
    model="contract-review",
    messages=[{"role": "user", "content": "帮我审一下这份保密协议：..."}],
)
```

需要结构化输入或流式输出时用原生 REST 接口：

```bash
curl -N localhost:8080/v1/capabilities/weekly-report/invoke \
  -H "Authorization: Bearer demo" \
  -d '{"inputs": {"region": "APAC"}, "stream": true}'
```

查看用量（管理员 Key）：

```bash
curl "localhost:8080/admin/usage?since=24h" -H "Authorization: Bearer admin"
```

## 对外接口

| 接口 | 地址 | 说明 |
|---|---|---|
| OpenAI 兼容 | `POST /v1/chat/completions`、`GET /v1/models` | `model` 即能力 ID；支持流式；会话 ID 通过 `X-Wayport-Session` 头传递 |
| 原生 REST | `GET /v1/capabilities[/{id}]`、`POST /v1/capabilities/{id}/invoke` | 支持 `messages`、结构化 `inputs`、`session_id`、`stream` |
| A2A | `GET /a2a/{id}/.well-known/agent-card.json` | 目前提供 Agent Card；`message/send`、`message/stream` 计划中 |
| 管理 | `GET /admin/usage`、`/admin/usage/timeseries`、`/admin/capabilities`、`/admin/consumers`、`/admin/calls` | 按能力和调用方统计调用量、错误率、耗时、token |
| 管理界面 | `/ui/` | 总览、能力目录、调用方、最近调用；中英文、亮暗主题 |

## 适配器

| 适配器 | 状态 | 覆盖 |
|---|---|---|
| `dify` | ✅ | Dify 对话、Agent、Chatflow、文本生成、工作流应用（阻塞和流式） |
| `http-sse` | ✅ | 任何 JSON HTTP 接口的自研 Agent，可选 SSE 流式，靠配置字段映射接入，无需写代码 |
| `a2a` | 🚧 | 支持 A2A 协议的 Agent |
| Coze、FastGPT、LangGraph、ACP | 计划中 | |

写一个新适配器只需实现一个 Go 接口（`internal/adapter`），详见 [docs/zh-CN/architecture.md](docs/zh-CN/architecture.md)。

## 路线图

- [x] 从 YAML 加载能力目录
- [x] Dify 和 HTTP/SSE 适配器
- [x] OpenAI 兼容接口和 REST 接口，支持流式
- [x] 调用方 API Key、按能力授权、限流
- [x] 按能力和调用方的用量统计
- [ ] A2A 适配器和 A2A 任务接口
- [ ] SQLite / Postgres 持久化，网关侧会话映射
- [x] 管理界面（只读：总览、能力目录、调用方、最近调用）
- [ ] 在界面里编辑能力和 Key
- [ ] OpenTelemetry 链路、以 MCP 工具暴露、异步任务
- [ ] 更多适配器：Coze、FastGPT、LangGraph Platform、ACP

## 开发

```bash
make test        # Go 测试
make web         # 构建管理界面到 internal/webui/dist（需要 Node 22 + pnpm）
cd web && pnpm dev   # 界面开发服务器 :5173，代理到 :8080 上的网关
```

## 许可证

[Apache-2.0](LICENSE)
