# Wayport 的 Dify 外部入口

这份部署包适用于一台运行 systemd 的 Linux x86-64 主机。网关在已有 Dify 旁边单独启动。业务应用按能力分批更新基础地址和凭证，各自决定切换时间。

## 接入范围

业务应用的基础地址为 `https://gateway.example/dify/{能力ID}/v1`，请求头使用 `Authorization: Bearer <Wayport 调用方密钥>`。每个能力绑定一个已发布的 Dify App 和该 App 自己的服务端密钥。配置里的上游地址包含 `/v1`。给每个调用方配置实际需要的能力列表。

| 方法和相对路径 | 用途 | 网关行为 |
|---|---|---|
| GET /info | 应用信息 | 保留应用描述与模式 |
| GET /messages/{message_id}/suggested | 推荐追问 | 转发消息 ID 与终端用户 |
| POST /chat-messages/{task_id}/stop | 停止一次对话生成 | 保留任务 ID、请求体和 Dify 返回状态 |
| GET /parameters | 应用参数 | 转发查询和 Dify 响应 |
| GET /messages | 历史消息、分页 | 保留 user、conversation_id 和分页参数 |
| POST /chat-messages | 对话或续聊 | 保留请求体、会话 ID、阻塞响应和 SSE 事件 |
| POST /workflows/run | 工作流 | 保留结构化输入、节点事件、最终输出和业务错误 |

Dify 定义的其他端点目前不在这条入口上。迁移前请核对该业务应用实际使用的路由，包括文件上传、停止工作流等低频操作。读取历史需要沿用原来的 Dify App 和终端用户标识。Wayport 的调用方凭证授权整个能力；同一能力内的终端用户身份由受信任的业务后端提供。请把调用方密钥放在业务后端。

原生 REST 的流式 `done` 事件携带可用的 `outputs`、`upstream_session_id` 和 `usage`。OpenAI 兼容对话在首个事件已有会话 ID 时设置 `X-Wayport-Session`，流中首次出现该 ID 的块还携带 `wayport_session`；下一轮用同名请求头传回。需要 Dify 专有事件的客户端使用上表的 Dify 入口。

## 在目标机上验包

从独立交付渠道取得归档的 SHA-256，先核对外部校验值。进入解压后的目录，再检查文件清单和程序版本。黑盒验收需要 Python 3.8+，会启动一个临时 Wayport 进程以及仅监听本机的合成上游。测试环境和监听端口由脚本生成。

```sh
sha256sum wayport-*-linux-amd64.tar.gz
tar -xzf wayport-*-linux-amd64.tar.gz
cd wayport-*-linux-amd64
sha256sum -c SHA256SUMS
./wayport -version
python3 acceptance.py --binary ./wayport --out "./evidence-$(date +%s)"
```

`report.json` 记录实际运行的二进制摘要、随机运行标识、逐项断言和结果。用 `upstream.json` 对照本次运行的请求与响应摘要、终端用户、会话 ID 和上游应用密钥是否匹配。原始输入全部由脚本生成，实际密钥不写入证据。流式用例先等待客户端收到第一帧，再释放上游后续帧。失败时脚本以非零状态退出。

## 在独立端口启动

以下命令适用于首次安装。系统服务管理器读取权限为 0600 的环境文件，进程以动态服务用户运行。准备好配置和环境文件后再启动服务。

```sh
sudo install -d /opt/wayport /etc/wayport
sudo install -m 0755 wayport /opt/wayport/wayport
sudo install -m 0644 wayport.yaml /etc/wayport/wayport.yaml
sudo install -m 0600 wayport.env.example /etc/wayport/wayport.env
sudoedit /etc/wayport/wayport.env /etc/wayport/wayport.yaml
sudo install -m 0644 wayport.service /etc/systemd/system/wayport.service
sudo systemctl daemon-reload
sudo systemctl enable --now wayport
curl --fail --silent --show-error http://127.0.0.1:8181/healthz
sudo journalctl -u wayport -n 20 --no-pager
```

在环境文件中设置 `DIFY_API_BASE`、`DIFY_CHAT_KEY`、`DIFY_WORKFLOW_KEY`、`WAYPORT_CLIENT_KEY` 和 `WAYPORT_ADMIN_KEY`。上游地址必须是从网关进程可达的地址。模板中的回环地址适用于网关与 Dify 的对外入口在同一主机的情况。健康接口仅说明 Wayport 已启动；有效应用凭证和每个上游能力须分别验收。

为业务客户端配置独立的 HTTPS 入口，仅将 `/dify/` 转至 Wayport。外部反代与 Wayport 在同一主机网络命名空间时可使用 `127.0.0.1:8181`。若反代在容器内，须为两者配置互通的内网地址或容器网络；容器的回环地址指向该容器自身。为 SSE 关闭代理缓冲，设置能容纳实际最长工作流的读取超时。示例为新域名中的 location：

```nginx
location /dify/ {
    proxy_pass http://127.0.0.1:8181;
    proxy_http_version 1.1;
    proxy_buffering off;
    proxy_read_timeout 600s;
}
```

## 切换一个调用方

1. 为这个调用方分配 Wayport 凭证，并把能力绑定到与旧入口相同的 Dify App。记录原基础地址、旧凭证的配置位置和当前版本。
2. 获得对目标 Dify 应用的业务测试授权后，用同一个终端用户先取参数和一页历史，再跑一笔独立测试对话或工作流。核对原有会话可续聊、首帧能及时到达、结构化结果完整，以及管理台出现该调用方的记录。有效密钥的元数据查询也可能更新 Dify 的密钥使用时间。
3. 只切换这一个调用方的基础地址和凭证。避免将同一笔可能有副作用的工作流同时发到两个入口。需要恢复时从下一笔请求起改回原配置，让已开始的请求完成。

用量统计保留本进程最近十万条调用，重启后从零开始。对话生成和工作流执行计入调用记录，全部 Dify 兼容路由参与授权和限流；入口直接拒绝的请求不计入能力执行次数。工作流可能仅提供 token 总数。持久用量账本、多实例共享限流、A2A 任务执行属于后续能力。

## 在管理台测试协议

打开 `/ui/#/playground`，用管理员密钥登录，再在页面填写 Wayport 调用方密钥。选择能力、协议和操作后，点击「发送请求」。OpenAI 模型列表、REST 能力详情和 A2A Agent Card 由 Wayport 本机返回。执行请求可传入结构化 `inputs`，也可以勾选 SSE 查看流式事件。配置中的 `input_schema.required` 用于生成请求模板。

在解压的发布包目录运行 `python3 playground_lab.py --binary ./wayport`，可以启动仅监听本机的独立测试网关和模拟 Dify。脚本打印地址及两份临时密钥文件的位置，按 Ctrl+C 结束。正式入口打开 Dify 操作会在点击发送后访问该能力绑定的真实应用。
