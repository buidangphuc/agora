"""Fault-injecting, OpenAI-compatible fake LLM provider for the e2e stack.

Change ai-path-resilience, design D8. Stdlib only (``http.server`` + threads), so the image
is a bare ``python:3.12-alpine`` with this one file.

Routes
------
POST /v1/chat/completions         streaming (SSE) and non-streaming chat completions
GET  /v1/models                   a minimal model list (some SDKs probe it)
GET  /_requests?contains=<s>      recorded chat requests whose raw body contains ``s``
POST /_mode                       set global per-target modes, e.g. {"primary": "500"}
GET  /_mode                       the current global modes
POST /_reset                      clear recorded requests, ingested bodies and global modes
POST /api/public/ingestion        Langfuse batch ingestion (recorded, answered 207)
POST /api/public/otel/v1/traces   OTLP/HTTP protobuf trace export, recorded as a Langfuse-style JSON batch
                                  (one event per span: id, traceId, name, tags, metadata), answered 200
GET  /_ingested?contains=<s>      recorded ingestion / OTLP bodies containing ``s``
GET  /healthz                     liveness

Behaviour
---------
The target is the request's ``model`` field. Its mode comes from, in order: a directive in
the last user message (``[[fake primary=429 fb1=ok fb2=ok]]``, keys are model names), then
the global mode set with ``POST /_mode``, then ``ok``.

Modes: ``ok`` | ``429`` | ``500`` | ``400`` | ``hang`` | ``break2``. ``break2`` streams two
content chunks and then drops the connection mid-body (no terminating chunk, no ``[DONE]``).
``hang`` accepts the request and never answers until the client goes away.

Replies are ``"[<model>] "`` followed by words, so a test can tell which target answered.
Usage is 11 prompt / 7 completion tokens, in the final chunk when the request set
``stream_options.include_usage`` and always in a non-streaming reply.

Judge replies
-------------
A chat request that asks for structured output (``response_format`` ``json_schema`` or
``json_object``, which Langfuse 4.x LLM-as-a-judge sends) is a judge call: the reply content
is a JSON object with one field per property of the request's schema: numbers get ``<s>``,
booleans ``<s> >= 0.5``, strings ``"llm-fake fixed judgement"`` (without a schema:
``{"score": <s>, "reasoning": ...}``). A request with a
non-empty ``tools`` list is answered with exactly one tool call to the first offered tool
(``finish_reason`` ``tool_calls``), streaming or not, with those arguments.
``<s>`` is the value of ``judge_score=<x>`` in a ``[[fake ...]]`` directive found anywhere in
the request (any message, any role), default 0.8; a value that is not a number in [0, 1]
answers 400. ``judge_verdict=pass|fail`` (default pass for enum fields) sets enum fields
(the value if listed, else the first option) and booleans (``pass`` is true); any other value
answers 400. Modes (``POST /_mode {"judge": "500"}``, ``[[fake judge=429]]``) apply to judge
requests like to any other. Other requests behave as described above.

Guard judge (eval-inline-guard)
-------------------------------
A request whose model is ``guard-judge`` answers ``{"verdict": ..., "critique": ...}`` as plain
content. The steps come from ``script=pass+fail+...`` in a directive found anywhere in the request,
counted per ``gid=<id>`` directive (the last step repeats): ``pass``, ``fail`` (critique from
``crit=<words_with_underscores>``), ``error`` (HTTP 500), ``malformed`` (not JSON), ``slow<s>``
(sleep, then pass). GET ``/api/public/v2/prompts/<name>`` is answered with a text prompt of the requested version and
recorded (``GET /_prompt_gets``). Any other chat request carrying ``gid`` gets ``#<n>`` appended to its reply
(n = how many such requests that gid made) and the full reply recorded as ``reply``.
"""

from __future__ import annotations

import argparse
import gzip
import json
import re
import select
import socket
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

MODES = ("ok", "429", "500", "400", "hang", "break2")
PROMPT_TOKENS = 11
COMPLETION_TOKENS = 7
JUDGE_DEFAULT_SCORE = 0.8
JUDGE_REASONING = "llm-fake fixed judgement"
REPLY_WORDS = ("xin", "chào", "đây", "là", "câu", "trả", "lời", "thử", "nghiệm")
# Text the fake puts in its error bodies; tests assert it never reaches a client.
PROVIDER_ERROR_TEXT = "fake-provider-secret-detail"
HANG_LIMIT_S = 120.0

_DIRECTIVE = re.compile(r"\[\[fake\s+([^\]]*)\]\]")
GUARD_JUDGE_MODEL = "guard-judge"
GUARD_SLOW_PREFIX = "slow"
PROMPT_PATHS = ("/api/public/v2/prompts/", "/api/public/prompts/")


class State:
    """Everything the fake remembers; one instance per server."""

    def __init__(self) -> None:
        self.lock = threading.Lock()
        self.requests: list[dict] = []
        self.ingested: list[dict] = []
        self.modes: dict[str, str] = {}
        self.gid_calls: dict[str, int] = {}
        self.prompt_gets: list[dict] = []
        self.seq = 0
        self.stop = threading.Event()

    def reset(self) -> None:
        with self.lock:
            self.requests.clear()
            self.ingested.clear()
            self.modes.clear()
            self.gid_calls.clear()
            self.prompt_gets.clear()

    def next_seq(self) -> int:
        with self.lock:
            self.seq += 1
            return self.seq


def parse_directive(text: str) -> dict[str, str]:
    """``[[fake primary=429 fb1=ok]]`` -> ``{"primary": "429", "fb1": "ok"}`` (last one wins)."""
    found: dict[str, str] = {}
    for block in _DIRECTIVE.findall(text or ""):
        for pair in block.split():
            key, sep, value = pair.partition("=")
            if sep and key:
                found[key] = value
    return found


def all_text(messages: list) -> str:
    parts: list[str] = []
    for message in messages or []:
        content = message.get("content") if isinstance(message, dict) else None
        if isinstance(content, str):
            parts.append(content)
        elif isinstance(content, list):
            parts.extend(p.get("text", "") for p in content if isinstance(p, dict))
    return "\n".join(parts)


def guard_step(script: str, call: int) -> str:
    steps = [s for s in script.split("+") if s] or ["pass"]
    return steps[min(call, len(steps) - 1)]


def last_user_text(messages: list) -> str:
    for message in reversed(messages or []):
        if isinstance(message, dict) and message.get("role") == "user":
            content = message.get("content")
            if isinstance(content, str):
                return content
            if isinstance(content, list):  # content parts
                return " ".join(
                    p.get("text", "") for p in content if isinstance(p, dict) and p.get("text")
                )
    return ""


def resolve_mode(model: str, messages: list, global_modes: dict[str, str]) -> str:
    directive = parse_directive(last_user_text(messages))
    mode = directive.get(model) or global_modes.get(model) or "ok"
    return mode if mode in MODES else "ok"


def _strings(node: object) -> list[str]:
    if isinstance(node, str):
        return [node]
    if isinstance(node, dict):
        return [t for v in node.values() for t in _strings(v)]
    if isinstance(node, list):
        return [t for v in node for t in _strings(v)]
    return []


def judge_score(body: dict) -> float:
    """Value of ``judge_score`` in any directive of the request; ValueError when invalid."""
    raw = None
    for text in _strings(body):
        found = parse_directive(text).get("judge_score")
        if found is not None:
            raw = found
    if raw is None:
        return JUDGE_DEFAULT_SCORE
    try:
        score = float(raw)
    except ValueError:
        raise ValueError(f"judge_score must be a number in [0, 1], got {raw!r}") from None
    if not 0.0 <= score <= 1.0:
        raise ValueError(f"judge_score must be a number in [0, 1], got {raw!r}")
    return score


def judge_verdict(body: dict) -> str | None:
    raw = None
    for text in _strings(body):
        found = parse_directive(text).get("judge_verdict")
        if found is not None:
            raw = found
    if raw is None:
        return None
    if raw not in ("pass", "fail"):
        raise ValueError(f"judge_verdict must be pass or fail, got {raw!r}")
    return raw


def judge_tool_name(body: dict) -> str | None:
    tools = body.get("tools")
    if not isinstance(tools, list) or not tools:
        return None
    first = tools[0]
    function = first.get("function") if isinstance(first, dict) else None
    name = function.get("name") if isinstance(function, dict) else None
    return str(name) if name else "judge"


def wants_structured_output(body: dict) -> bool:
    fmt = body.get("response_format")
    return isinstance(fmt, dict) and fmt.get("type") in ("json_schema", "json_object")


def structured_reply(body: dict, score: float, verdict: str | None = None) -> dict:
    fmt = body.get("response_format") or {}
    schema = (fmt.get("json_schema") or {}).get("schema") or {}
    props = schema.get("properties")
    if not isinstance(props, dict) or not props:
        return {"score": score, "reasoning": JUDGE_REASONING}
    reply: dict = {}
    for name, spec in props.items():
        kind = spec.get("type") if isinstance(spec, dict) else None
        options = spec.get("enum") if isinstance(spec, dict) else None
        if isinstance(options, list) and options:
            wanted = verdict or "pass"
            reply[name] = wanted if wanted in options else options[0]
        elif kind in ("number", "integer"):
            reply[name] = score
        elif kind == "boolean":
            reply[name] = (verdict == "pass") if verdict else score >= 0.5
        else:
            reply[name] = JUDGE_REASONING
    return reply


_VARIED = re.compile(r"\[\[varied-list:(\d+):(-?\d+)\]\]")
_FEATURE = re.compile(r"feature:\s*([\w-]+)")
_SCENARIO = re.compile(r"scenario:\s*([\w-]+)")
_STEMS = (
    "Cho mình hỏi",
    "Bạn có thể cho biết",
    "Xin tư vấn giúp mình",
    "Mình muốn biết",
    "Shop ơi, cho hỏi",
)


def varied_list(text: str) -> list[str] | None:
    """``[[varied-list:N:seed]]`` -> N distinct, deterministic Vietnamese questions."""
    found = _VARIED.search(text or "")
    if not found:
        return None
    count, seed = int(found.group(1)), int(found.group(2))
    feature = _FEATURE.search(text)
    scenario = _SCENARIO.search(text)
    label = (
        f"{feature.group(1) if feature else 'chung'} {scenario.group(1) if scenario else 'chung'}"
    )
    return [
        f"{_STEMS[(i + seed) % len(_STEMS)]} về {label} đợt {seed} câu số {i + 1}?"
        for i in range(count)
    ]


_OFFERED = re.compile(r"^- (?:<listing><title>)?(.+?)(?:</title>)? \| giá ", re.MULTILINE)


def reply_words(model: str) -> list[str]:
    return [f"[{model}] ", *(w + " " for w in REPLY_WORDS)]


def usage() -> dict:
    return {
        "prompt_tokens": PROMPT_TOKENS,
        "completion_tokens": COMPLETION_TOKENS,
        "total_tokens": PROMPT_TOKENS + COMPLETION_TOKENS,
    }


def _chunk(cid: str, model: str, created: int, delta: dict, finish: str | None) -> dict:
    return {
        "id": cid,
        "object": "chat.completion.chunk",
        "created": created,
        "model": model,
        "choices": [{"index": 0, "delta": delta, "finish_reason": finish}],
    }


def _decode(raw: bytes, encoding: str | None) -> str:
    if encoding and "gzip" in encoding.lower():
        try:
            raw = gzip.decompress(raw)
        except OSError:
            pass
    return raw.decode("utf-8", errors="replace")


def _pb_fields(buf: bytes):
    i = 0
    while i < len(buf):
        key, i = _pb_varint(buf, i)
        num, wire = key >> 3, key & 7
        if wire == 0:
            val, i = _pb_varint(buf, i)
        elif wire == 1:
            val, i = buf[i : i + 8], i + 8
        elif wire == 2:
            n, i = _pb_varint(buf, i)
            val, i = buf[i : i + n], i + n
        elif wire == 5:
            val, i = buf[i : i + 4], i + 4
        else:
            raise ValueError(f"unsupported wire type {wire}")
        yield num, wire, val


def _pb_varint(buf: bytes, i: int) -> tuple[int, int]:
    shift = result = 0
    while True:
        b = buf[i]
        i += 1
        result |= (b & 0x7F) << shift
        if not b & 0x80:
            return result, i
        shift += 7


def _otlp_any(buf: bytes):
    for num, wire, val in _pb_fields(buf):
        if num == 1 and wire == 2:
            return val.decode("utf-8", errors="replace")
        if num in (2, 3) and wire == 0:
            return bool(val) if num == 2 else val
        if num == 5 and wire == 2:
            return [_otlp_any(v) for n, w, v in _pb_fields(val) if n == 1 and w == 2]
    return None


def _otlp_meta_value(value):
    if isinstance(value, str) and value[:1] in "{[":
        try:
            return json.loads(value)
        except ValueError:
            return value
    return value


def _otlp_events(raw: bytes) -> list[dict]:
    events = []
    for n1, _, rs in _pb_fields(raw):
        if n1 != 1:
            continue
        for n2, _, ss in _pb_fields(rs):
            if n2 != 2:
                continue
            for n3, _, span in _pb_fields(ss):
                if n3 != 2:
                    continue
                ev: dict = {"id": "", "traceId": "", "name": "", "tags": [], "metadata": {}}
                for num, _, val in _pb_fields(span):
                    if num == 1:
                        ev["traceId"] = val.hex()
                    elif num == 2:
                        ev["id"] = val.hex()
                    elif num == 5:
                        ev["name"] = val.decode("utf-8", errors="replace")
                    elif num == 9:
                        key, value = "", None
                        for k, _, v in _pb_fields(val):
                            if k == 1:
                                key = v.decode("utf-8", errors="replace")
                            elif k == 2:
                                value = _otlp_any(v)
                        if key == "langfuse.trace.tags" and isinstance(value, list):
                            ev["tags"].extend(str(t) for t in value)
                        elif key.startswith("langfuse.trace.metadata."):
                            ev["metadata"][key.removeprefix("langfuse.trace.metadata.")] = (
                                _otlp_meta_value(value)
                            )
                        elif key == "langfuse.trace.metadata" and isinstance(value, str):
                            parsed = _otlp_meta_value(value)
                            if isinstance(parsed, dict):
                                ev["metadata"].update(parsed)
                        elif key == "user.id":
                            ev["userId"] = value
                        elif key.startswith("langfuse.observation.metadata."):
                            ev.setdefault("observationMetadata", {})[
                                key.removeprefix("langfuse.observation.metadata.")
                            ] = _otlp_meta_value(value)
                        elif key in ("langfuse.observation.output", "langfuse.trace.output"):
                            ev["output"] = _otlp_meta_value(value)
                events.append(ev)
    return events


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    server_version = "llm-fake/1"
    state: State  # set on the generated subclass

    def log_message(self, fmt: str, *args) -> None:  # noqa: A003 - quiet; /_requests is the log
        return

    # ── plumbing ─────────────────────────────────────────────────────────
    def _body(self) -> bytes:
        length = int(self.headers.get("Content-Length") or 0)
        return self.rfile.read(length) if length else b""

    def _json(self, status: int, payload: object, headers: dict[str, str] | None = None) -> None:
        data = json.dumps(payload, ensure_ascii=False).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        for key, value in (headers or {}).items():
            self.send_header(key, value)
        self.end_headers()
        self.wfile.write(data)

    def _query(self) -> dict[str, list[str]]:
        return parse_qs(urlparse(self.path).query)

    def _path(self) -> str:
        return urlparse(self.path).path

    def _client_gone(self) -> bool:
        try:
            readable, _, _ = select.select([self.connection], [], [], 0)
            if not readable:
                return False
            return self.connection.recv(1, socket.MSG_PEEK) == b""
        except (OSError, ValueError):
            return True

    def _write_chunk(self, payload: bytes) -> None:
        self.wfile.write(f"{len(payload):X}\r\n".encode() + payload + b"\r\n")
        self.wfile.flush()

    def _sse(self, obj: object) -> None:
        data = obj if isinstance(obj, str) else json.dumps(obj, ensure_ascii=False)
        self._write_chunk(f"data: {data}\n\n".encode())

    # ── routes ───────────────────────────────────────────────────────────
    def do_GET(self) -> None:  # noqa: N802
        path = self._path()
        if path == "/healthz":
            self._json(200, {"status": "ok"})
        elif path == "/_requests":
            needle = (self._query().get("contains") or [""])[0]
            with self.state.lock:
                rows = [r for r in self.state.requests if needle in r["raw"]]
            self._json(
                200, {"requests": [{k: v for k, v in r.items() if k != "raw"} for r in rows]}
            )
        elif path == "/_prompt_gets":
            with self.state.lock:
                self._json(200, {"gets": list(self.state.prompt_gets)})
        elif path.startswith(PROMPT_PATHS):
            query = {k: v[0] for k, v in self._query().items()}
            with self.state.lock:
                self.state.prompt_gets.append({"path": path, "query": query})
            name = path.rsplit("/", 1)[-1]
            self._json(
                200,
                {
                    "name": name,
                    "version": int(query.get("version", 1)),
                    "type": "text",
                    "prompt": "You are the Agora shopping assistant. (fake prompt)",
                    "labels": [query.get("label", "production")],
                    "tags": [],
                    "config": {},
                },
            )
        elif path == "/_ingested":
            needle = (self._query().get("contains") or [""])[0]
            with self.state.lock:
                rows = [r for r in self.state.ingested if needle in r["body"]]
            self._json(200, {"ingested": rows})
        elif path == "/_mode":
            with self.state.lock:
                self._json(200, dict(self.state.modes))
        elif path == "/v1/models":
            self._json(200, {"object": "list", "data": [{"id": "primary", "object": "model"}]})
        elif path == "/api/public/projects":  # Langfuse auth_check
            self._json(200, {"data": [{"id": "fake", "name": "fake"}]})
        elif path.startswith("/api/public/"):  # prompt fetch etc.: not found -> SDK falls back
            self._json(404, {"message": "not found"})
        else:
            self._json(404, {"error": {"message": "not found"}})

    def do_POST(self) -> None:  # noqa: N802
        path = self._path()
        raw = self._body()
        if path == "/v1/chat/completions":
            self._chat(raw)
        elif path == "/_mode":
            self._set_mode(raw)
        elif path == "/_reset":
            self.state.reset()
            self._json(200, {"ok": True})
        elif path == "/api/public/ingestion":
            self._record_ingest(path, raw)
            self._json(207, {"successes": [], "errors": []})
        elif path == "/api/public/otel/v1/traces":
            self._record_ingest(path, raw)
            self._json(200, {"partialSuccess": {}})
        else:
            self._json(404, {"error": {"message": "not found"}})

    def _set_mode(self, raw: bytes) -> None:
        try:
            body = json.loads(raw or b"{}")
        except ValueError:
            return self._json(400, {"error": "invalid json"})
        if not isinstance(body, dict):
            return self._json(400, {"error": "expected an object"})
        bad = {k: v for k, v in body.items() if v not in (None, "", *MODES)}
        if bad:
            return self._json(400, {"error": f"unknown modes {bad}", "modes": list(MODES)})
        with self.state.lock:
            for model, mode in body.items():
                if mode in (None, "", "ok"):
                    self.state.modes.pop(model, None)
                else:
                    self.state.modes[model] = mode
            self._json(200, dict(self.state.modes))

    def _record_ingest(self, path: str, raw: bytes) -> None:
        text = _decode(raw, self.headers.get("Content-Encoding"))
        if path == "/api/public/otel/v1/traces" and "json" not in (
            self.headers.get("Content-Type") or ""
        ):
            if "gzip" in (self.headers.get("Content-Encoding") or "").lower():
                try:
                    raw = gzip.decompress(raw)
                except OSError:
                    pass
            try:
                batch = [{"body": e} for e in _otlp_events(raw)]
                text = json.dumps({"batch": batch}, ensure_ascii=False)
            except (ValueError, IndexError):
                pass
        seq = self.state.next_seq()
        with self.state.lock:
            self.state.ingested.append({"seq": seq, "path": path, "body": text})

    # ── chat completions ─────────────────────────────────────────────────
    def _chat(self, raw: bytes) -> None:
        text = raw.decode("utf-8", errors="replace")
        try:
            body = json.loads(text)
        except ValueError:
            return self._json(400, {"error": {"message": "invalid json"}})
        model = str(body.get("model", ""))
        messages = body.get("messages") or []
        with self.state.lock:
            global_modes = dict(self.state.modes)
        mode = resolve_mode(model, messages, global_modes)
        record = {
            "seq": self.state.next_seq(),
            "time": time.time(),
            "model": model,
            "mode": mode,
            "stream": bool(body.get("stream")),
            "body": body,
            "raw": text,
            "client_disconnected": False,
        }
        with self.state.lock:
            self.state.requests.append(record)

        if mode == "429":
            return self._json(
                429,
                {
                    "error": {
                        "message": f"{PROVIDER_ERROR_TEXT}: rate limit reached",
                        "type": "rate_limit_exceeded",
                        "code": "rate_limit_exceeded",
                    }
                },
            )
        if mode == "500":
            return self._json(
                500,
                {"error": {"message": f"{PROVIDER_ERROR_TEXT}: internal error", "type": "server"}},
            )
        if mode == "400":
            return self._json(
                400,
                {
                    "error": {
                        "message": f"{PROVIDER_ERROR_TEXT}: bad request",
                        "type": "invalid_request_error",
                    }
                },
            )
        if mode == "hang":
            return self._hang(record)
        directive = parse_directive(all_text(messages))
        gid = directive.get("gid", "")
        if model == GUARD_JUDGE_MODEL:
            return self._guard_judge(body, record, directive)
        tool = judge_tool_name(body)
        structured = wants_structured_output(body)
        varied = varied_list(all_text(messages))
        if varied is not None and tool is None and not structured:
            words = [json.dumps(varied, ensure_ascii=False)]
            record["reply"] = words[0]
            if not body.get("stream"):
                return self._complete(model, words)
            return self._stream(model, body, broken=(mode == "break2"), words=words)
        words = None
        if gid and tool is None and not structured:
            with self.state.lock:
                n = self.state.gid_calls.get("chat:" + gid, 0)
                self.state.gid_calls["chat:" + gid] = n + 1
            offered = _OFFERED.findall(last_user_text(messages))
            words = [*reply_words(model), *(f"**{t.strip()}** " for t in offered), f"#{n + 1}"]
            record["reply"] = "".join(words)
        if tool is not None or structured:
            try:
                score = judge_score(body)
                verdict = judge_verdict(body)
            except ValueError as err:
                return self._json(
                    400, {"error": {"message": str(err), "type": "invalid_request_error"}}
                )
            arguments = json.dumps({"score": score, "reasoning": JUDGE_REASONING})
            if tool is not None:
                if not body.get("stream"):
                    return self._complete_tool(model, tool, arguments)
                return self._stream_tool(model, body, tool, arguments)
            words = [json.dumps(structured_reply(body, score, verdict))]
        if not body.get("stream"):
            return self._complete(model, words)
        self._stream(model, body, broken=(mode == "break2"), words=words)

    def _guard_judge(self, body: dict, record: dict, directive: dict[str, str]) -> None:
        gid = directive.get("gid", "")
        with self.state.lock:
            call = self.state.gid_calls.get("judge:" + gid, 0)
            self.state.gid_calls["judge:" + gid] = call + 1
        step = guard_step(directive.get("script", "pass"), call)
        critique = directive.get("crit", "").replace("_", " ")
        record["guard_step"] = step
        if step.startswith(GUARD_SLOW_PREFIX):
            time.sleep(float(step[len(GUARD_SLOW_PREFIX) :] or 5))
            step = "pass"
        if step == "error":
            return self._json(500, {"error": {"message": f"{PROVIDER_ERROR_TEXT}: internal error"}})
        if step == "malformed":
            words = ["this is not the verdict json"]
        else:
            words = [json.dumps({"verdict": step, "critique": critique if step == "fail" else ""})]
        if not body.get("stream"):
            return self._complete(str(body.get("model", "")), words)
        self._stream(str(body.get("model", "")), body, broken=False, words=words)

    def _hang(self, record: dict) -> None:
        deadline = time.monotonic() + HANG_LIMIT_S
        while time.monotonic() < deadline and not self.state.stop.is_set():
            if self._client_gone():
                record["client_disconnected"] = True
                break
            time.sleep(0.05)
        self.close_connection = True

    def _complete(self, model: str, words: list[str] | None = None) -> None:
        self._json(
            200,
            {
                "id": f"chatcmpl-{int(time.time() * 1000)}",
                "object": "chat.completion",
                "created": int(time.time()),
                "model": model,
                "choices": [
                    {
                        "index": 0,
                        "message": {
                            "role": "assistant",
                            "content": "".join(words or reply_words(model)),
                        },
                        "finish_reason": "stop",
                    }
                ],
                "usage": usage(),
            },
        )

    def _complete_tool(self, model: str, tool: str, arguments: str) -> None:
        self._json(
            200,
            {
                "id": f"chatcmpl-{int(time.time() * 1000)}",
                "object": "chat.completion",
                "created": int(time.time()),
                "model": model,
                "choices": [
                    {
                        "index": 0,
                        "message": {
                            "role": "assistant",
                            "content": None,
                            "tool_calls": [
                                {
                                    "id": "call_fake_judge",
                                    "type": "function",
                                    "function": {"name": tool, "arguments": arguments},
                                }
                            ],
                        },
                        "finish_reason": "tool_calls",
                    }
                ],
                "usage": usage(),
            },
        )

    def _stream_tool(self, model: str, body: dict, tool: str, arguments: str) -> None:
        include_usage = bool((body.get("stream_options") or {}).get("include_usage"))
        cid = f"chatcmpl-{int(time.time() * 1000)}"
        created = int(time.time())
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-cache")
        self.send_header("Transfer-Encoding", "chunked")
        self.end_headers()
        call = {
            "index": 0,
            "id": "call_fake_judge",
            "type": "function",
            "function": {"name": tool, "arguments": ""},
        }
        try:
            self._sse(_chunk(cid, model, created, {"role": "assistant", "content": None}, None))
            self._sse(_chunk(cid, model, created, {"tool_calls": [call]}, None))
            half = len(arguments) // 2
            for part in (arguments[:half], arguments[half:]):
                delta = {"tool_calls": [{"index": 0, "function": {"arguments": part}}]}
                self._sse(_chunk(cid, model, created, delta, None))
            self._sse(_chunk(cid, model, created, {}, "tool_calls"))
            if include_usage:
                final = _chunk(cid, model, created, {}, None)
                final["choices"] = []
                final["usage"] = usage()
                self._sse(final)
            self._sse("[DONE]")
            self.wfile.write(b"0\r\n\r\n")
            self.wfile.flush()
        except (BrokenPipeError, ConnectionResetError, OSError):
            self.close_connection = True

    def _stream(self, model: str, body: dict, broken: bool, words: list[str] | None = None) -> None:
        include_usage = bool((body.get("stream_options") or {}).get("include_usage"))
        cid = f"chatcmpl-{int(time.time() * 1000)}"
        created = int(time.time())
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-cache")
        self.send_header("Transfer-Encoding", "chunked")
        self.end_headers()
        try:
            self._sse(_chunk(cid, model, created, {"role": "assistant", "content": ""}, None))
            for index, word in enumerate(words or reply_words(model)):
                self._sse(_chunk(cid, model, created, {"content": word}, None))
                time.sleep(0.01)
                if broken and index == 1:
                    # Two content chunks went out: drop the socket without the final
                    # zero-length chunk, so the client sees a truncated body.
                    self.close_connection = True
                    self.connection.shutdown(socket.SHUT_RDWR)
                    return
            self._sse(_chunk(cid, model, created, {}, "stop"))
            if include_usage:
                final = _chunk(cid, model, created, {}, None)
                final["choices"] = []
                final["usage"] = usage()
                self._sse(final)
            self._sse("[DONE]")
            self.wfile.write(b"0\r\n\r\n")
            self.wfile.flush()
        except (BrokenPipeError, ConnectionResetError, OSError):
            self.close_connection = True


def make_server(host: str = "127.0.0.1", port: int = 0) -> tuple[ThreadingHTTPServer, State]:
    state = State()
    handler = type("BoundHandler", (Handler,), {"state": state})
    server = ThreadingHTTPServer((host, port), handler)
    server.daemon_threads = True
    return server, state


def main(argv: list[str] | None = None) -> None:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--host", default="0.0.0.0")  # noqa: S104 - container-local fake
    parser.add_argument("--port", type=int, default=8099)
    args = parser.parse_args(argv)
    server, state = make_server(args.host, args.port)
    print(f"llm-fake listening on {args.host}:{server.server_address[1]}", flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        state.stop.set()
        server.server_close()


if __name__ == "__main__":
    main()
