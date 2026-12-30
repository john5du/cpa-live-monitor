#!/usr/bin/env python3
"""本地页面预览：读取 internal/web/dist 构建后的静态文件并用合成数据模拟管理接口。"""
import json
import os
import re
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Event
from urllib.parse import parse_qs, urlparse

ROOT = Path(__file__).resolve().parent.parent / "internal" / "web" / "dist"
RESOURCE = "/v0/resource/plugins/live-monitor/"
API = "/v0/management/plugins/live-monitor/"
MIME = {
    ".html": "text/html; charset=utf-8",
    ".js": "text/javascript; charset=utf-8",
    ".css": "text/css; charset=utf-8",
    ".svg": "image/svg+xml",
}
def resolve_asset(name):
    """每次请求解析当前 dist 文件，前端重新构建换哈希文件名后无需重启预览服务。"""
    if name == "open":
        rel, mime = "index.html", MIME[".html"]
    elif name == "icon.svg":
        rel, mime = "icon.svg", MIME[".svg"]
    elif name.startswith("assets/") and ".." not in name and "\\" not in name:
        suffix = Path(name).suffix
        if suffix not in MIME:
            return None
        rel, mime = name, MIME[suffix]
    else:
        return None
    target = (ROOT / rel).resolve()
    if not target.is_relative_to(ROOT.resolve()) or not target.is_file():
        return None
    return rel, mime
MODEL_RE = re.compile(r"^[a-zA-Z0-9][a-zA-Z0-9._:/+()\-]{0,95}$")
CLOUD_MODELS = ["deepseek-chat", "deepseek-reasoner", "gpt-5.4", "gpt-5.3-codex", "claude-sonnet-4-6"]
ALIASES = {"deepseek-v4.1-flash": "deepseek-chat"}
CLEARED = Event()
ACCOUNTS = {
    "demo-acct-0001": {"provider": "workbuddy", "auth_type": "oauth", "email": "preview@example.invalid", "note": "演示账号", "priority": 0, "status": "active"},
    "demo-acct-0002": {"provider": "codex", "auth_type": "oauth", "email": "codex@example.invalid", "label": "预览账号", "priority": 0, "status": "active"},
}


def deepseek_metrics(now):
    alias = ALIASES.get("deepseek-v4.1-flash")
    result = {
        "input": 87832, "output": 256, "cache_read": 86912, "cache_write": 0,
        "reasoning": 26, "cache_rate": 86912 / 87832, "ttft_ms": 1150, "latency_ms": 1840,
        "cost_usd": None,
    }
    if alias:
        result["cost_usd"] = {
            "input": 0.00009, "cache_read": 0.00022, "cache_write": 0, "output": 0.00021,
            "total": 0.00052, "cloud": True, "priced_as": alias,
        }
    return result


SESSION_CODEX_KEY = "a1b2c3d4e5f60718293a4b5c"
SESSION_CODEX_ID = "codex:019c8a10-1111-4222-8333-444455556666"
SESSION_LCP_KEY = "b2c3d4e5f60718293a4b5c6d"
SESSION_LCP_ID = "lcp:v1:" + "9f2c41ab" * 8


def build_rows():
    if CLEARED.is_set():
        return []
    now = int(time.time() * 1000)
    deepseek = deepseek_metrics(now)
    return [
        {
            "id": "preview-active", "started_ms": now - 33000, "status": "active",
            "requested_model": "gpt-6.3-astra", "model": "gpt-6.3-astra", "effort": "high",
            "service_tier": "priority",
            "protocol": "openai-response", "stream": True, "provider": "codex", "account": "demo-acct-0002",
            "client_ip": "192.0.2.10", "metrics": None,
            "_session": (SESSION_CODEX_KEY, SESSION_CODEX_ID, False, "", ""),
        },
        {
            "id": "preview-deepseek", "started_ms": now - 52000, "completed_ms": now - 50200, "duration_ms": 1800,
            "status": "succeeded", "code": 200, "requested_model": "deepseek-v4.1-flash", "model": "deepseek-v4.1-flash",
            "effort": "max", "protocol": "openai-response", "stream": True, "provider": "workbuddy",
            "account": "demo-acct-0001", "client_ip": "192.0.2.10", "metrics": deepseek,
            "_session": (SESSION_LCP_KEY, SESSION_LCP_ID, True, "", ""),
        },
        {
            "id": "preview-gpt", "started_ms": now - 42000, "completed_ms": now - 34000, "duration_ms": 8000,
            "status": "succeeded", "code": 200, "requested_model": "gpt-6.3-astra", "model": "gpt-6.3-astra",
            "service_tier": "auto",
            "effort": "high", "protocol": "openai-response", "stream": True, "provider": "codex",
            "account": "demo-acct-0002", "client_ip": "192.0.2.10",
            "metrics": {
                "service_tier": "auto", "effective_service_tier": "priority", "response_service_tier": "default",
                "input": 116358, "output": 140, "cache_read": 115783, "cache_write": 0, "reasoning": 0,
                "cache_rate": 115783 / 116358, "ttft_ms": 5850, "latency_ms": 7940,
                "cost_usd": {"input": 0.000092, "cache_read": 0.000092, "cache_write": 0, "output": 0.000112, "total": 0.000296, "cloud": True},
            },
            "_session": (SESSION_CODEX_KEY, SESSION_CODEX_ID, False, "codex:019c8a10-0000-4222-8333-000000000000", "c3d4e5f60718293a4b5c6d7e"),
        },
        {
            "id": "preview-failed", "started_ms": now - 71000, "completed_ms": now - 70900, "duration_ms": 100,
            "status": "failed", "code": 400, "requested_model": "deepseek-v4.1-flash", "model": "deepseek-v4.1-flash",
            "protocol": "openai-response", "stream": False, "provider": "workbuddy", "account": "demo-acct-0001",
            "metrics": None,
        },
    ]


def public_row(row):
    return {k: v for k, v in row.items() if not k.startswith("_")}


def session_view(rows, cur):
    meta = cur.get("_session")
    if not meta:
        return None
    key, sid, inferred, pid, pkey = meta
    peers = sorted((r for r in rows if r.get("_session") and r["_session"][0] == key), key=lambda r: r["started_ms"])
    sums = {}
    for field in ("input", "output", "cache_read", "cache_write"):
        vals = [r["metrics"][field] for r in peers if r.get("metrics") and r["metrics"].get(field) is not None]
        sums[field] = sum(vals) if vals else None
    costs = [r["metrics"]["cost_usd"]["total"] for r in peers if r.get("metrics") and r["metrics"].get("cost_usd")]
    accounts = {r["account"] for r in peers if r.get("account")}
    items = [{
        "id": r["id"], "seq": i + 1, "started_ms": r["started_ms"], "duration_ms": r.get("duration_ms"),
        "requested_model": r.get("requested_model", ""), "model": r.get("model", ""), "provider": r.get("provider", ""),
        "account": r.get("account", ""), "status": r.get("status", ""), "code": r.get("code"),
        "ttft_ms": r.get("metrics", {}).get("ttft_ms") if r.get("metrics") else None,
        "cache_rate": r.get("metrics", {}).get("cache_rate") if r.get("metrics") else None,
        "cost": r["metrics"]["cost_usd"]["total"] if r.get("metrics") and r["metrics"].get("cost_usd") else None,
    } for i, r in enumerate(peers)]
    return {
        "key": key, "id": sid, "inferred": inferred or None, "parent_id": pid or None, "parent_key": pkey or None,
        "total": len(peers), "active": sum(r["status"] == "active" for r in peers), "account_count": len(accounts),
        **sums, "cost": sum(costs) if costs else None, "items": items,
    }


def page(query):
    status = query.get("status", ["all"])[0]
    term = query.get("q", [""])[0].strip().lower()
    session_key = query.get("session_key", [""])[0]
    if session_key and not re.fullmatch(r"[0-9a-f]{24}", session_key):
        return None
    offset = max(0, int(query.get("offset", ["0"])[0] or 0))
    limit = max(1, min(100, int(query.get("limit", ["50"])[0] or 50)))
    rows = build_rows()
    active = sum(r["status"] == "active" for r in rows)
    if session_key:
        rows = [r for r in rows if r.get("_session") and r["_session"][0] == session_key]
    rows = [r for r in rows if status in ("", "all") or r["status"] == status]
    if term:
        rows = [r for r in rows if term in " ".join(str(r.get(k, "")) for k in ("requested_model", "model", "provider", "account", "client_ip")).lower()]
    rows.sort(key=lambda r: (0 if r["status"] == "active" else 1, -r["started_ms"], r["id"]))
    data = {"server_time_ms": int(time.time() * 1000), "active_count": active, "total": len(rows), "items": [public_row(r) for r in rows[offset:offset + limit]]}
    if query.get("accounts", [""])[0] == "1":
        data["accounts"] = {} if CLEARED.is_set() else ACCOUNTS
    return data


def detail(query):
    ident = query.get("id", [""])[0]
    rows = build_rows()
    for row in rows:
        if row["id"] != ident:
            continue
        attempts = []
        if row["status"] != "active":
            attempts.append({
                "selected_ms": row["started_ms"], "account": row.get("account", ""), "model": row.get("model", ""),
                "provider": row.get("provider", ""), "served_model": row.get("requested_model", ""),
                "reported_ms": row.get("completed_ms"), "usage": row.get("metrics"),
            })
        return {**public_row(row), "attempts": attempts, "session": session_view(rows, row)}
    return None


def validate_aliases(aliases):
    if not isinstance(aliases, dict) or len(aliases) > 256:
        return None
    out = {}
    for source, target in aliases.items():
        if not isinstance(source, str) or not isinstance(target, str):
            return None
        source, target = source.strip(), target.strip()
        if not MODEL_RE.match(source) or not MODEL_RE.match(target) or source == target or source in out:
            return None
        out[source] = target
    for start in out:
        seen, cur = set(), start
        while cur in out:
            if cur in seen:
                return None
            seen.add(cur)
            cur = out[cur]
    return out


class Handler(BaseHTTPRequestHandler):
    server_version = "LiveMonitorPreview"

    def log_message(self, fmt, *args):
        pass

    def send_json(self, status, payload):
        body = json.dumps(payload, ensure_ascii=False).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def read_body(self):
        try:
            length = int(self.headers.get("Content-Length", "0") or 0)
        except ValueError:
            return None
        if length < 0 or length > 64 * 1024:
            return None
        return self.rfile.read(length)

    def route(self):
        url = urlparse(self.path)
        query = parse_qs(url.query)
        if url.path.startswith(RESOURCE):
            name = url.path[len(RESOURCE):]
            asset = resolve_asset(name)
            if not asset:
                self.send_error(404)
                return
            file_name, mime = asset
            try:
                body = (ROOT / file_name).read_bytes()
            except OSError:
                self.send_error(404)
                return
            self.send_response(200)
            self.send_header("Content-Type", mime)
            self.send_header("Cache-Control", "no-store")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            if self.command != "HEAD":
                self.wfile.write(body)
            return

        if not url.path.startswith(API):
            self.send_error(404)
            return
        resource = url.path[len(API):]
        method = self.command

        if resource == "watch":
            if method in ("POST", "PUT", "DELETE"):
                self.send_response(204)
                self.end_headers()
            else:
                self.send_error(404)
            return
        if resource == "prices":
            if method == "POST":
                self.send_json(200, {"models": len(CLOUD_MODELS)})
            else:
                self.send_error(404)
            return
        if resource == "requests" and method == "GET":
            data = page(query)
            if data is None:
                self.send_error(400)
            else:
                self.send_json(200, data)
            return
        if resource == "requests" and method == "DELETE":
            if not re.fullmatch(r"[0-9a-f]{32}", query.get("viewer", [""])[0]):
                self.send_error(400)
                return
            CLEARED.set()
            self.send_response(204)
            self.end_headers()
            return
        if resource == "detail" and method == "GET":
            item = detail(query)
            if item is None:
                self.send_response(404)
                self.end_headers()
            else:
                self.send_json(200, item)
            return
        if resource == "settings":
            if method == "GET":
                self.send_json(200, {"price_aliases": ALIASES, "cloud_models": CLOUD_MODELS})
                return
            if method == "PUT":
                body = self.read_body()
                if body is None:
                    self.send_error(413)
                    return
                try:
                    req = json.loads(body)
                    aliases = validate_aliases(req.get("price_aliases")) if isinstance(req, dict) and set(req) == {"price_aliases"} and req.get("price_aliases") is not None else None
                except (ValueError, UnicodeDecodeError):
                    aliases = None
                if aliases is None:
                    self.send_json(400, {})
                    return
                ALIASES.clear()
                ALIASES.update(aliases)
                self.send_json(200, {"price_aliases": ALIASES, "cloud_models": CLOUD_MODELS})
                return
        self.send_error(404)

    do_GET = do_HEAD = do_POST = do_PUT = do_DELETE = route


def main():
    port = int(os.environ.get("PORT", "8787"))
    server = ThreadingHTTPServer(("127.0.0.1", port), Handler)
    print(f"打开 http://127.0.0.1:{port}{RESOURCE}open")
    print("输入任意管理密钥（例如 preview）即可查看；仅本地合成数据，不连接 CPA。")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()


if __name__ == "__main__":
    main()
