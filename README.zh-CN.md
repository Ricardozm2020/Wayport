<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/banner-dark-zh.png">
  <img alt="Wayport：公司里所有 Agent 的统一出口" src="docs/images/banner-light-zh.png">
</picture>

<div align="center">
  <p>
    <a href="README.md">English</a> · <strong>简体中文</strong>
  </p>
  <p>
    <a href="https://github.com/Ricardozm2020/Wayport/actions/workflows/ci.yml"><img src="https://github.com/Ricardozm2020/Wayport/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="Apache-2.0"></a>
    <img src="https://img.shields.io/badge/go-1.24-00ADD8?logo=go&logoColor=white" alt="Go 1.24">
    <img src="https://img.shields.io/badge/single%20binary-UI%20included-257de0" alt="单个二进制，自带界面">
    <img src="https://img.shields.io/badge/status-early%20preview-orange" alt="早期预览">
  </p>
</div>

# Wayport

**Wayport** 是一个开源的 **Agent 能力网关**。一个团队里，Agent 往往到处都是：几个 Dify 应用、一套自研的智能体引擎、一个用某个 Agent SDK 写的服务，每个都有自己的接口、鉴权和会话方式。Wayport 给它们装上同一个大门：每个 Agent 登记一次，成为一项**能力**；开发者用同一把 Key、同一种方式调用所有能力；管理者在一个地方看到谁在调用什么、调用多少、效果如何。

> [!NOTE]
> Wayport 还在早期阶段。Dify 和 HTTP/SSE 适配器、OpenAI 兼容接口和 REST 接口、API Key、用量统计和带协议测试的管理界面已经可用；A2A 调用和持久化是下一步。欢迎 Star 关注进展，或者提 issue 分享想法。

## 💡 为什么是 Wayport

- 🔌 **所有 Agent 一套接口**：任何能力都可以通过 OpenAI 兼容接口（`model` 填能力 ID）、支持结构化输入的原生 REST 接口调用，A2A 提供能力发现。现有的 OpenAI SDK 代码不用改。
- 🧩 **用适配器接入，不用改造**：Dify 的对话、Agent、工作流应用开箱即用。用 JSON over HTTP（可带 SSE 流式）的自研 Agent，在配置文件里做字段映射就能接入，不用写代码。
- 📚 **能力目录**：每个 Agent 都有名称、负责人、标签和输入 schema，并自动生成 A2A Agent Card，人和其他 Agent 都能查到有哪些能力可用。
- 🔑 **按调用方管理 Key 和配额**：每个应用或团队有自己的 Key、可调用能力白名单和限流。Key 只存哈希；不在白名单里的能力，对它来说就是不存在。
- 📊 **知道什么在被用**：按能力和调用方统计调用量、错误率、耗时和 token，排出最常用的能力，也列出没人调用的能力。
- 📦 **一个二进制**：Go 编写，管理界面内嵌。运行二进制或 Docker 镜像即可，不需要其他依赖。

## 🖼️ 预览

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/ui-overview-dark-zh.png">
    <img src="docs/images/ui-overview-light-zh.png" alt="Wayport 管理界面总览：调用趋势、最常用的能力、调用最多的应用、无人调用的能力" width="900">
  </picture>
</p>
<p align="center"><sub>演示模式下的管理界面和示例流量。另外还有能力目录、调用方列表和实时调用记录，支持中英文和亮暗主题。</sub></p>

## 🚀 快速开始

不用任何配置，用模拟 Agent 和一周的示例流量先看看效果：

```bash
go run github.com/Ricardozm2020/wayport/cmd/wayport@latest -demo
# 打开 http://localhost:8080/ui/ ，管理员密钥填 demo-admin
```

接入你自己的 Agent：

```bash
git clone https://github.com/Ricardozm2020/Wayport && cd Wayport
cp examples/wayport.yaml wayport.yaml      # 在这里描述你的 Agent 和调用方
export WAYPORT_DEMO_KEY=demo WAYPORT_ADMIN_KEY=admin
make build && ./bin/wayport -config wayport.yaml
```

在 `/ui/` 登录后，打开侧栏的「协议测试」，或点击能力目录中任一能力的「测试」。输入 Wayport 调用方密钥，选择协议和操作，再点「发送请求」。OpenAI 模型列表、REST 能力详情和 A2A Agent Card 都在网关本机返回。Dify 操作会访问配置的上游。应用若有结构化入参，请填写 `inputs`；OpenAI SDK 可通过 `extra_body={"inputs": ...}` 传给 Wayport。勾选「流式响应」可逐条查看 SSE。

要演练对话、工作流和流式响应，可在仓库根目录运行 `python3 scripts/playground_lab.py --binary ./bin/wayport`。脚本启动一个独立的本机 Wayport 和模拟 Dify，打印界面地址及两份临时密钥文件的位置。按 Ctrl+C 关闭。

配置里的一项能力长这样：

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

用任何 OpenAI SDK 调用：

```python
from openai import OpenAI

client = OpenAI(base_url="http://localhost:8080/v1", api_key="demo")
reply = client.chat.completions.create(
    model="contract-review",
    messages=[{"role": "user", "content": "帮我审一下这份保密协议：..."}],
)
```

需要结构化输入或流式输出时用 REST 接口：

```bash
curl -N localhost:8080/v1/capabilities/weekly-report/invoke \
  -H "Authorization: Bearer demo" \
  -d '{"inputs": {"region": "APAC"}, "stream": true}'
```

## 🧭 工作原理

```mermaid
flowchart LR
  subgraph callers [调用方]
    A[业务应用]
    S[后端服务]
    O[其他 Agent]
  end
  subgraph wp [Wayport]
    N["OpenAI 兼容 · REST · A2A"]
    K["Key · 授权 · 限流"]
    C[能力目录]
    U[用量记录]
    N --> K --> C
    K -.-> U
  end
  subgraph agents [Agent]
    D[Dify 应用]
    H[自研引擎<br/>HTTP / SSE]
    X[A2A Agent]
  end
  A & S & O --> N
  C --> D & H & X
```

每次调用都会经过鉴权、白名单和限流检查，由该能力的适配器转换协议，并且无论成功失败都会记入用量。架构细节和适配器写法见 [docs/zh-CN/architecture.md](docs/zh-CN/architecture.md)。

### 对外接口

现有 Dify 客户端可按应用迁移：基础地址使用 `/dify/{能力ID}/v1`，凭证使用 Wayport 调用方密钥。兼容入口覆盖对话、工作流、应用信息与参数、消息历史、推荐追问和停止生成。[Linux 部署、验包与切换](docs/zh-CN/dify-release.md)。

| 接口 | 地址 | 说明 |
|---|---|---|
| OpenAI 兼容 | `POST /v1/chat/completions`、`GET /v1/models` | `model` 即能力 ID；支持流式；会话 ID 通过 `X-Wayport-Session` 头传递 |
| 原生 REST | `GET /v1/capabilities[/{id}]`、`POST /v1/capabilities/{id}/invoke` | 支持 `messages`、结构化 `inputs`、`session_id`、`stream` |
| A2A | `GET /a2a/{id}/.well-known/agent-card.json` | 目前提供 Agent Card；`message/send`、`message/stream` 计划中 |
| 管理接口 | `/admin/usage`、`/admin/usage/timeseries`、`/admin/capabilities`、`/admin/consumers`、`/admin/calls` | 需要管理员密钥 |
| 管理界面 | `/ui/` | 总览、能力目录、协议测试、调用方、最近调用 |

### 适配器

| 适配器 | 状态 | 覆盖 |
|---|---|---|
| `dify` | ✅ | Dify 对话、Agent、Chatflow、文本生成、工作流应用，阻塞和流式 |
| `http-sse` | ✅ | 任何 JSON HTTP 接口的自研 Agent，可选 SSE 流式，靠字段映射配置 |
| `a2a` | 🚧 | 支持 A2A 协议的 Agent |
| Coze、FastGPT、LangGraph、ACP | 计划中 | |

## 🤔 Wayport 和其他网关的区别

- **模型网关**（LiteLLM、New API、Higress 等）路由的是**模型**。你可以把 Dify 应用伪装成一个“模型”，但 Agent 不是模型：它有会话、要结构化输入、会跑长任务、会返回文件和结构化结果。Wayport 把 Agent 当 Agent 对待，不做模型路由；如果你的 Agent 需要模型网关，放在旁边一起用即可。
- **MCP / Agent 网关**（如 agentgateway）代理的是**已经**支持 MCP 或 A2A 的 Agent。Wayport 负责适配那些还不支持的，也可以放在这类网关后面。

## 🗺️ 路线图

- [x] 从 YAML 加载能力目录
- [x] Dify 和 HTTP/SSE 适配器
- [x] OpenAI 兼容接口和 REST 接口，支持流式
- [x] 调用方 API Key、按能力授权、限流
- [x] 按能力和调用方的用量统计
- [x] 管理界面、协议测试和演示模式
- [ ] A2A 适配器和 A2A 任务接口
- [ ] SQLite / Postgres 持久化，网关侧会话映射
- [ ] 在界面里编辑能力和 Key
- [ ] OpenTelemetry 链路、以 MCP 工具暴露、异步任务
- [ ] 更多适配器：Coze、FastGPT、LangGraph Platform、ACP

## 🛠️ 开发

```bash
make test             # Go 测试（带 -race）
make web              # 构建管理界面到 internal/webui/dist（需要 Node 22 + pnpm）
make demo             # 构建并以演示模式运行
cd web && pnpm dev    # 界面开发服务器 :5173，代理到 :8080 上的网关
```

构建好的界面 `internal/webui/dist` 会提交进仓库，这样 `go install` 装出来的就带界面；CI 会检查它和源码一致。欢迎贡献，尤其是新的适配器，见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 📄 许可证

[Apache-2.0](LICENSE)
