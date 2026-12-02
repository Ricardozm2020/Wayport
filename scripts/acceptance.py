#!/usr/bin/env python3
"""Black-box Dify gateway acceptance. All listeners are local; all data are synthetic."""
import argparse
import contextlib
import hashlib
import http.client
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import sys
import tempfile
import threading
import time
import uuid
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlencode, urlsplit


def digest(data):
    return hashlib.sha256(data).hexdigest()


def encode(value):
    return json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode()


def event(value):
    return b"data: " + encode(value) + b"\n\n"


def require(condition, detail):
    if not condition:
        raise AssertionError(detail)


class Fixture(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def respond(self):
        path = urlsplit(self.path).path
        raw = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        req = json.loads(raw) if raw else {}
        state = self.server
        auth = self.headers.get("Authorization")
        metadata = path in ("/v1/info", "/v1/parameters")
        workflow_app = path.endswith("/workflows/run") or (metadata and auth == "Bearer " + state.workflow_key)
        key = state.workflow_key if workflow_app else state.chat_key
        valid_key = self.headers.get("Authorization") == "Bearer " + key
        entry = dict(method=self.command, path=self.path, body_sha256=digest(raw),
                     app_key_matched=valid_key, trace_id=self.headers.get("X-Trace-Id"), trace_session=self.headers.get("X-Trace-Session-Id"), user=req.get("user"))
        state.trace.append(entry)
        status = 200
        ctype = "application/json"
        chunks = []
        if not valid_key:
            status, body = 401, {"code": "unauthorized"}
        elif path == "/v1/info":
            body = {"mode": "workflow" if workflow_app else "advanced-chat", "receipt": state.nonce}
        elif path == "/v1/messages/" + state.nonce + "/suggested":
            body = {"data": ["next question"], "receipt": state.nonce}
        elif path == "/v1/chat-messages/" + state.nonce + "/stop":
            body = {"result":"success"}
        elif path == "/v1/parameters":
            fields = [{"text-input": {"variable": "region", "required": True}}] if workflow_app else []
            body = {"user_input_form": fields, "receipt": state.nonce}
        elif path == "/v1/messages":
            query = parse_qs(urlsplit(self.path).query)
            if query.get("conversation_id") == [state.nonce] and query.get("user") == [state.history_user]:
                body = {"data": [{"id": state.nonce, "answer": "earlier answer"}], "has_more": False}
            else:
                status, body = 404, {"code":"conversation_not_exists"}
        elif path == "/v1/chat-messages" and req.get("conversation_id") and (
            req["conversation_id"] != state.nonce or req.get("user") != state.history_user
        ):
            status, body = 404, {"code":"conversation_not_exists"}
        elif req.get("query") == "upstream-error":
            status, body = 422, {"code": "invalid_param", "message": state.nonce, "status": 422}
        elif path in ("/v1/chat-messages", "/v1/workflows/run"):
            workflow = path.endswith("/workflows/run")
            flow = {"status": "succeeded", "outputs": {"text": "ready", "score": 7, "receipt": state.nonce}, "total_tokens": 39}
            if "ledger_id" in req.get("inputs", {}):
                flow["outputs"]["ledger_id"] = req["inputs"]["ledger_id"]
            chat = {"answer": "hello", "conversation_id": state.nonce, "message_id": state.nonce, "task_id": state.nonce,
                    "metadata": {"usage": {"prompt_tokens": 2, "completion_tokens": 3}}}
            if req.get("response_mode") == "streaming":
                ctype = "Text/Event-Stream" if req.get("query") == "hold-stream" else "text/event-stream"
                if workflow:
                    frames = [{"event": "workflow_started", "task_id": state.nonce},
                              {"event": "node_finished", "data": {"id": state.nonce}},
                              {"event": "workflow_finished", "data": flow}]
                else:
                    frames = [{"event": "agent_message", "answer": "hel", "conversation_id": state.nonce},
                              {"event": "agent_message", "answer": "lo", "conversation_id": state.nonce},
                              {"event": "message", **chat}, {"event": "message_end", **chat}]
                if req.get("query") == "truncated":
                    frames = frames[:1]
                if req.get("query") == "sse-error":
                    frames = [frames[0], {"event": "error", "message": "fixture failure"}]
                chunks = list(map(event, frames))
            else:
                body = {"data": flow} if workflow else chat
        else:
            status, body = 404, {"code": "not_found"}
        if not chunks:
            chunks = [encode(body)]
        entry.update(response_sha256=digest(b"".join(chunks)), response_status=status)
        entry["request"] = req  # synthetic inputs only
        self.send_response(status)
        self.send_header("Content-Type", ctype)
        self.send_header("X-Request-Id", state.nonce)
        if ctype == "application/json":
            self.send_header("Content-Length", str(len(chunks[0])))
        self.end_headers()
        for index, chunk in enumerate(chunks):
            self.wfile.write(chunk)
            self.wfile.flush()
            if index == 0 and req.get("query") == "hold-stream":
                if not state.release_stream.wait(8):
                    return

    do_GET = do_POST = respond


def free_port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


class Run:
    def __init__(self, binary, out):
        self.binary, self.out = binary.resolve(), out
        self.nonce = str(uuid.uuid4())
        self.consumer, self.admin = secrets.token_hex(20), secrets.token_hex(20)
        self.port = free_port()
        self.checks = []
        self.up = ThreadingHTTPServer(("127.0.0.1", 0), Fixture)
        self.up.nonce, self.up.trace = self.nonce, []
        self.up.history_user = "synthetic user/" + self.nonce
        self.up.chat_key, self.up.workflow_key = secrets.token_hex(20), secrets.token_hex(20)
        self.up.release_stream = threading.Event()

    def check(self, name, condition, evidence=None):
        self.checks.append({"check": name, "passed": bool(condition), "evidence": evidence})
        require(condition, name + " failed: " + str(evidence))
        print("PASS", name, flush=True)

    @contextlib.contextmanager
    def running(self):
        worker = threading.Thread(target=self.up.serve_forever, daemon=True)
        worker.start()
        try:
            with tempfile.TemporaryDirectory() as tmp, (self.out / "gateway.log").open("w") as log:
                cfg = Path(tmp) / "wayport.yaml"
                addr = "http://127.0.0.1:" + str(self.up.server_port) + "/v1"
                cfg.write_text(f"""listen: "127.0.0.1:{self.port}"
admin_key_env: WP_TEST_ADMIN
capabilities:
  - {{id: chat, adapter: dify, endpoint: "{addr}", options: {{api_key_env: WP_TEST_CHAT}}}}
  - {{id: flow, adapter: dify, endpoint: "{addr}", input_schema: {{type: object, required: [region], properties: {{region: {{type: string}}}}}}, options: {{mode: workflow, api_key_env: WP_TEST_FLOW}}}}
  - {{id: hidden, adapter: dify, endpoint: "{addr}", options: {{api_key_env: WP_TEST_CHAT}}}}
consumers:
  - {{id: sample, key_env: WP_TEST_CONSUMER, capabilities: [chat, flow]}}
  - {{id: limited, key_env: WP_TEST_LIMITED, rate_limit_per_minute: 1, capabilities: [chat]}}
""")
                self.limited = secrets.token_hex(20)
                env = {**os.environ, "WP_TEST_ADMIN": self.admin, "WP_TEST_CONSUMER": self.consumer,
                       "WP_TEST_CHAT": self.up.chat_key, "WP_TEST_FLOW": self.up.workflow_key, "WP_TEST_LIMITED": self.limited}
                # Fail before launching or making a request if another local service owns this port.
                with socket.socket() as probe:
                    probe.bind(("127.0.0.1", self.port))
                proc = subprocess.Popen([str(self.binary), "-config", str(cfg)], env=env, stdout=log, stderr=log)
                try:
                    deadline = time.monotonic() + 12
                    while time.monotonic() < deadline:
                        require(proc.poll() is None, "gateway exited, see gateway.log")
                        try:
                            status, _, body = self.request("/healthz", key="")
                            require(status == 200 and json.loads(body) == {"status": "ok"}, "unexpected health response")
                            break
                        except OSError:
                            time.sleep(.05)
                    else:
                        raise TimeoutError("health check timed out")
                    yield
                finally:
                    self.up.release_stream.set()
                    if proc.poll() is None:
                        proc.terminate()
                        proc.wait(timeout=12)
        finally:
            self.up.shutdown()
            worker.join()
            self.up.server_close()

    def request(self, path, data=None, key=None, hold=False):
        conn = http.client.HTTPConnection("127.0.0.1", self.port, timeout=5)
        try:
            conn.request("GET" if data is None else "POST", path, data, {
                "Authorization": "Bearer " + (self.consumer if key is None else key),
                "Content-Type": "application/json","X-Trace-Id":self.nonce,"X-Trace-Session-Id":""})
            resp = conn.getresponse()
            if hold:
                first = resp.readline() + resp.readline()
                self.up.release_stream.set()
                self.check("SSE first frame arrives before upstream finishes", first.startswith(b"data: ") and self.nonce.encode() in first)
                raw = first + resp.read()
            else:
                raw = resp.read()
            return resp.status, resp.headers, raw
        finally:
            conn.close()

    def native(self, path, body=None, expected=200, hold=False):
        raw = encode(body) if body is not None else None
        before = len(self.up.trace)
        status, headers, result = self.request(path, raw, hold=hold)
        require(len(self.up.trace) == before + 1, "expected exactly one upstream request")
        receipt = self.up.trace[-1]
        evidence = dict(path=path, status=status, client_sha256=digest(result), upstream_sha256=receipt["response_sha256"])
        self.check(path + (" " + body.get("response_mode", "") if body else ""),
                   status == expected == receipt["response_status"] and digest(result) == receipt["response_sha256"]
                   and digest(raw or b"") == receipt["body_sha256"] and receipt["app_key_matched"]
                   and receipt["trace_id"]==self.nonce and receipt["trace_session"]==""
                   and receipt["method"] == ("POST" if body is not None else "GET")
                   and receipt["path"] == "/v1/" + path.split("/v1/", 1)[1]
                   and headers["X-Request-Id"] == self.nonce, evidence)
        return result

    def exercise(self):
        self.check("health", json.loads(self.request("/healthz")[2]) == {"status": "ok"})
        user = self.up.history_user
        params = urlencode({"user": user})
        self.native("/dify/chat/v1/info")
        self.native("/dify/chat/v1/parameters?" + params)
        params_flow = json.loads(self.native("/dify/flow/v1/parameters"))
        self.check("workflow key selects its own app parameters", params_flow["user_input_form"][0]["text-input"]["variable"] == "region")
        _, _, catalog = self.request("/admin/capabilities", key=self.admin)
        modes = {cap["id"]: cap.get("dify_mode") for cap in json.loads(catalog)["data"]}
        self.check("playground distinguishes configured Dify app modes", modes == {"chat": "chat", "hidden": "chat", "flow": "workflow"})
        self.native("/dify/chat/v1/messages/" + self.nonce + "/suggested?" + params)
        self.native("/dify/chat/v1/chat-messages/" + self.nonce + "/stop", {"user":user})
        self.native("/dify/chat/v1/messages?" + urlencode({"conversation_id": self.nonce, "user": user, "limit": 20}))
        self.native("/dify/chat/v1/messages?" + urlencode({"conversation_id":self.nonce,"user":"other synthetic user"}),expected=404)
        chat = dict(user=user, inputs={"tag": self.nonce}, query="hello", response_mode="blocking",
                    files=[], auto_generate_name=False)
        self.native("/dify/chat/v1/chat-messages", chat)
        self.native("/dify/chat/v1/chat-messages", {**chat, "response_mode":"streaming", "query":"hold-stream",
                                                   "conversation_id":self.nonce}, hold=True)
        flow = dict(user=user, inputs={"region":"APAC","trace":self.nonce}, response_mode="blocking")
        for mode in ["blocking","streaming"]:
            self.native("/dify/flow/v1/workflows/run", {**flow,"response_mode":mode})
        self.native("/dify/chat/v1/chat-messages", {**chat,"query":"upstream-error"}, 422)
        for query in ("sse-error","truncated"):
            self.native("/dify/chat/v1/chat-messages", {**chat,"query":query,"response_mode":"streaming"})
        before = len(self.up.trace)
        for endpoint, key, code in [("/dify/chat/v1/parameters", "",401),
                                    ("/dify/hidden/v1/parameters",self.consumer,404),
                                    ("/dify/chat/v1/unregistered",self.consumer,404)]:
            self.check("access "+str(code)+" "+endpoint, self.request(endpoint,key=key)[0] == code)
        self.check("denied requests never reached upstream",len(self.up.trace)==before)
        self.request("/dify/chat/v1/parameters",key=self.limited)
        before=len(self.up.trace)
        self.check("per-consumer limit",self.request("/dify/chat/v1/parameters",key=self.limited)[0]==429 and len(self.up.trace)==before)
        prompt={"model":"chat","user":user,"messages":[{"role":"user","content":"hello"}],"stream":True}
        status,headers,wire=self.request("/v1/chat/completions",encode(prompt))
        frames=[json.loads(l[6:]) for l in wire.splitlines() if l.startswith(b"data: {")]
        text="".join(f["choices"][0]["delta"].get("content","") for f in frames)
        self.check("OpenAI stream returns one answer and session",status==200 and headers["X-Wayport-Session"]==self.nonce and text=="hello" and b"data: [DONE]" in wire)
        conn=http.client.HTTPConnection("127.0.0.1",self.port,timeout=5)
        try:
            conn.request("POST","/v1/chat/completions",encode({**prompt,"stream":False}),{"Authorization":"Bearer "+self.consumer,"X-Wayport-Session":headers["X-Wayport-Session"]})
            res=conn.getresponse()
            reply=json.loads(res.read())
            self.check("follow-up uses the upstream conversation",res.status==200 and reply["choices"][0]["message"]["content"]=="hello" and self.up.trace[-1]["request"].get("conversation_id")==self.nonce)
        finally:
            conn.close()
        status,_,wire=self.request("/v1/capabilities/flow/invoke",encode({"stream":True,"inputs":flow["inputs"]}))
        final=json.loads(wire.split(b"event: done\ndata: ")[1].splitlines()[0])
        self.check("REST workflow stream preserves final output and total tokens",status==200 and final["outputs"]=={"text":"ready","score":7,"receipt":self.nonce} and final["usage"]["total_tokens"]==39 and self.up.trace[-1]["request"]["response_mode"]=="streaming")
        _,_,raw=self.request("/admin/calls?limit=30",key=self.admin)
        rows=json.loads(raw)["data"]
        native=[r for r in rows if r["api"]=="dify"]
        self.check("admin counts successes, HTTP and in-stream failures",len(native)==7 and sum(not r["ok"] for r in native)==3 and all(r["consumer"]=="sample" for r in native),
                   [{"capability":r["capability"],"ok":r["ok"],"tokens":r["usage"]["total_tokens"]} for r in native])
        st=json.loads(self.request("/admin/usage",key=self.admin)[2])["overall"]
        self.check("admin totals match fixture",st["calls"]==10 and st["total_tokens"]==137,st)
        fields = {"ledger_id": 9007199254740993, "region": "sample"}
        for path, body in [("/v1/chat/completions", {"model": "flow", "messages": []}),
                           ("/v1/capabilities/flow/invoke", {})]:
            status, _, _ = self.request(path, encode({**body, "inputs": fields}))
            self.check("structured inputs reach workflow intact via " + path,
                       status == 200 and self.up.trace[-1]["request"]["inputs"] == fields)


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary",type=Path,required=True)
    parser.add_argument("--out",type=Path,required=True,help="new evidence directory")
    args=parser.parse_args()
    args.out.mkdir(parents=True,exist_ok=False)
    run=Run(args.binary,args.out)
    report={"upstream":"isolated HTTP fixture","run_id":run.nonce,"binary_sha256":digest(run.binary.read_bytes()),
            "version":subprocess.check_output([str(run.binary),"-version"],text=True).strip(),"checks":run.checks}
    try:
        with run.running():
            run.exercise()
        report["passed"]=True
    except Exception as err:
        report.update(passed=False,error=str(err))
        raise
    finally:
        (args.out/"upstream.json").write_text(json.dumps(run.up.trace,indent=2)+"\n")
        (args.out/"report.json").write_text(json.dumps(report,indent=2)+"\n")
        print("Evidence:",args.out)
    return 0


if __name__=="__main__":
    sys.exit(main())
