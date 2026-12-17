"""Helpers for ai/assistant_guard, assistant_arms, assistant_synthetic_tag and assistant_metrics
(change eval-inline-guard).

Black box: buyers call `AIService.ShoppingAssistant` through the gateway (Connect JSON); the eval
service principal and principal-less calls go straight to team-ai over gRPC with grpcurl (the
gateway overwrites client principal metadata). The judge and the replier are llm-fake: the judge
verdicts are scripted per call with a `[[fake gid=<id> script=pass+fail crit=<words>]]` directive
inside the question (see fakes/llm_fake/server.py). Traces are read from the fake's Langfuse
ingestion endpoint. team-ai is recreated with compose/assistant-guard.override.yaml, once per
distinct environment, and restored when the test process exits.
"""

from __future__ import annotations

import atexit
import json
import os
import re
import secrets
import string
import subprocess
import time
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

import httpx

from tests.e2e.support import agr_support as agr
from tests.e2e.support import apr_support as apr
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

OVERLAY = pe.REPO_ROOT / "platform-e2e" / "compose" / "assistant-guard.override.yaml"
AI_PROTO_DIR = pe.REPO_ROOT / "team-ai" / "proto"
AI_ADDR = os.getenv("TEAM_AI_GRPC_ADDR", "team-ai-svc:50060")
GUARD_JUDGE = "guard-judge"
SYNTH_ID = "service-eval-synth"
ARM_FLAG = "assistant-arm"
FLIPT_NS = "default"
TRACE_S = 60.0
SETTLE_S = 4.0
GENERAL_Q = "LISTING tư vấn giúp mình"
HOLD_BUDGET_S = 0.8

SAFE = {
    "price": (
        "Mình chưa chắc chắn về giá chính xác của sản phẩm này. "
        "Bạn vui lòng xem giá hiện tại trên trang sản phẩm nhé."
    ),
    "stock": (
        "Mình chưa xác nhận được tình trạng còn hàng. "
        "Bạn vui lòng kiểm tra trên trang sản phẩm hoặc nhắn người bán nhé."
    ),
    "returns": (
        "Để chắc chắn về điều kiện đổi trả, bạn vui lòng xem trang Chính sách đổi trả "
        "hoặc liên hệ người bán nhé."
    ),
    "cod": (
        "Để biết sản phẩm có hỗ trợ thanh toán khi nhận hàng (COD) không, "
        "bạn vui lòng xem ở bước thanh toán nhé."
    ),
}
QUESTIONS = {
    "price": "LISTING giá bao nhiêu",
    "stock": "LISTING còn hàng không",
    "returns": "LISTING có được đổi trả không",
    "cod": "LISTING ship COD được không",
    "general": "NOMATCH",
}


def letters(n: int = 12) -> str:
    return "".join(secrets.choice(string.ascii_lowercase) for _ in range(n))


@dataclass
class Call:
    gid: str
    question: str
    status: int
    body: dict[str, Any]
    elapsed_s: float
    token: str = ""
    principal: str = ""
    code: str = ""

    @property
    def request_id(self) -> str:
        return str(self.body.get("requestId", ""))

    @property
    def reply(self) -> str:
        return str(self.body.get("replyText", ""))

    @property
    def cards(self) -> list[dict[str, Any]]:
        return self.body.get("productCards") or []


@dataclass
class Bag:
    word: str = ""
    nomatch: str = field(default_factory=lambda: "zq" + letters(10))
    calls: list[Call] = field(default_factory=list)
    attachment: str = ""
    baseline_ids: list[str] = field(default_factory=list)
    extra: dict[str, Any] = field(default_factory=dict)

    @property
    def last(self) -> Call:
        assert self.calls, "no ShoppingAssistant call was made"
        return self.calls[-1]


def bag(world: World) -> Bag:
    return world.state.extra.setdefault("ig", Bag())


_listing_word: dict[str, str] = {}


def ensure_listing(world: World) -> str:
    b = bag(world)
    if b.word:
        return b.word
    if "word" not in _listing_word:
        word = agr.word(world)
        agr.publish(world, "ig-main", f"{word} áo khoác", price=250_000, stock=9)
        agr.wait_searchable(world, "ig-main")
        _listing_word["word"] = word
    b.word = _listing_word["word"]
    return b.word


def shape_question(world: World, text: str) -> str:
    b = bag(world)
    out = text.replace("SHARED", b.extra.get("shared", "SHARED"))
    if "LISTING" in out:
        out = out.replace("LISTING", ensure_listing(world))
    return out.replace("NOMATCH", b.nomatch)


def directive(gid: str, script: str = "", crit: str = "") -> str:
    parts = [f"gid={gid}"]
    if script:
        parts.append(f"script={script}")
    if crit:
        parts.append(f"crit={crit.replace(' ', '_')}")
    return "[[fake " + " ".join(parts) + "]]"


def unary_body(question: str) -> dict[str, Any]:
    return {"message": question}


# ── calls ────────────────────────────────────────────────────────────────
def ask_gateway(
    world: World,
    text: str,
    *,
    script: str = "",
    crit: str = "",
    token: str | None = None,
    headers: dict[str, str] | None = None,
    timeout: float = 30,
    record: bool = True,
) -> Call:
    gid = letters()
    question = f"{shape_question(world, text)} {directive(gid, script, crit)}"
    tok = token or s.buyer_of(world).token
    started = time.monotonic()
    resp = httpx.post(
        pe.gateway_url() + agr.ASSISTANT,
        json=unary_body(question),
        headers={
            "Authorization": f"bearer {tok}",
            "Content-Type": "application/json",
            **(headers or {}),
        },
        timeout=timeout,
    )
    elapsed = time.monotonic() - started
    try:
        parsed = resp.json()
    except ValueError:
        parsed = {}
    call = Call(
        gid,
        question,
        resp.status_code,
        parsed if resp.status_code == 200 else {},
        elapsed,
        token=tok,
        principal=s.subject(tok),
        code=pe.connect_code(resp),
    )
    if record:
        bag(world).calls.append(call)
    return call


def ask_direct(
    world: World,
    text: str,
    *,
    principal_id: str = "",
    principal_type: str = "",
    scopes: str = "ai:use",
    script: str = "",
    crit: str = "",
    extra_headers: dict[str, str] | None = None,
    user_id: str = "",
) -> Call:
    gid = letters()
    question = f"{shape_question(world, text)} {directive(gid, script, crit)}"
    headers: dict[str, str] = dict(extra_headers or {})
    if principal_id:
        headers["x-principal-id"] = principal_id
    if principal_type:
        headers["x-principal-type"] = principal_type
    if scopes:
        headers["x-principal-scopes"] = scopes
    cmd = [
        "run", "--rm", "--network", pe.stack_network(), "-v", f"{AI_PROTO_DIR}:/proto:ro",
        os.getenv("ERASURE_GRPCURL_IMAGE", "fullstorydev/grpcurl:latest"),
        "-plaintext", "-emit-defaults", "-import-path", "/proto",
        "-proto", "platform/ai/v1/ai.proto",
    ]  # fmt: skip
    for key, value in headers.items():
        cmd += ["-H", f"{key}: {value}"]
    cmd += [
        "-d", json.dumps({"user_id": user_id, "message": question}),
        AI_ADDR, "platform.ai.v1.AIService/ShoppingAssistant",
    ]  # fmt: skip
    started = time.monotonic()
    proc = pe.docker(*cmd, check=False, timeout=120)
    elapsed = time.monotonic() - started
    parsed: dict[str, Any] = {}
    code = "ok"
    if proc.returncode == 0:
        raw = json.loads(proc.stdout)
        parsed = {
            "replyText": raw.get("replyText", raw.get("reply_text", "")),
            "requestId": raw.get("requestId", raw.get("request_id", "")),
            "productCards": raw.get("productCards", raw.get("product_cards", [])),
        }
    else:
        m = re.search(r"Code:\s*(\w+)", proc.stderr + proc.stdout)
        code = m.group(1) if m else "grpcurl_error"
    call = Call(
        gid, question, 200 if proc.returncode == 0 else 500, parsed, elapsed,
        principal=principal_id, code=code,
    )  # fmt: skip
    bag(world).calls.append(call)
    return call


def register_buyers(world: World, count: int) -> list[str]:
    def one(_: int) -> str:
        return pe.register(world, "buyer")

    with ThreadPoolExecutor(max_workers=8) as pool:
        return list(pool.map(one, range(count)))


def ask_many(world: World, tokens: list[str], text: str, workers: int = 8) -> list[Call]:
    def one(tok: str) -> Call:
        return ask_gateway(world, text, token=tok, record=False)

    with ThreadPoolExecutor(max_workers=workers) as pool:
        return list(pool.map(one, tokens))


# ── fake provider records ────────────────────────────────────────────────
def provider_requests(call: Call) -> list[dict]:
    return apr.fake_requests(f"gid={call.gid}")


def judge_requests(call: Call) -> list[dict]:
    return [r for r in provider_requests(call) if r["model"] == GUARD_JUDGE]


def replier_requests(call: Call) -> list[dict]:
    return [r for r in provider_requests(call) if r["model"] != GUARD_JUDGE]


def replier_reply(call: Call, number: int) -> str:
    rows = [r for r in replier_requests(call) if r.get("reply")]
    assert len(rows) >= number, (
        f"the replier answered {len(rows)} time(s) for {call.gid}, wanted reply #{number}"
    )
    return str(rows[number - 1]["reply"]).strip()


def wait_provider(call: Call, want_judge: int, budget_s: float = 10.0) -> list[dict]:
    deadline = time.monotonic() + budget_s
    rows: list[dict] = []
    while time.monotonic() < deadline:
        rows = judge_requests(call)
        if len(rows) >= want_judge:
            return rows
        time.sleep(0.5)
    return rows


# ── traces (llm-fake Langfuse ingestion) ─────────────────────────────────
@dataclass
class Trace:
    ids: set[str]
    tags: set[str]
    metadata: dict[str, Any]
    bodies: list[str]
    outputs: list[Any] = field(default_factory=list)


def _events(raw: str) -> list[dict]:
    try:
        parsed = json.loads(raw)
    except ValueError:
        return []
    if isinstance(parsed, dict) and isinstance(parsed.get("batch"), list):
        return [
            e["body"]
            for e in parsed["batch"]
            if isinstance(e, dict) and isinstance(e.get("body"), dict)
        ]
    return [parsed] if isinstance(parsed, dict) else []


def trace_view(request_id: str) -> Trace | None:
    rows = apr.fake_ingested(request_id)
    events = [e for row in rows for e in _events(row["body"])]
    ids: set[str] = set()
    for ev in events:
        meta = ev.get("metadata") if isinstance(ev.get("metadata"), dict) else {}
        if meta.get("request_id") == request_id:
            ids.update(i for i in (ev.get("id"), ev.get("traceId")) if i)
    if not ids:
        return None
    everything = [e for row in apr.fake_ingested("") for e in _events(row["body"])]
    tags: set[str] = set()
    metadata: dict[str, Any] = {}
    outputs: list[Any] = []
    for ev in everything:
        if ev.get("id") in ids or ev.get("traceId") in ids:
            tags.update(ev.get("tags") or [])
            if isinstance(ev.get("metadata"), dict):
                metadata.update(ev["metadata"])
            if "output" in ev:
                outputs.append(ev["output"])
    return Trace(ids, tags, metadata, [row["body"] for row in rows], outputs)


def wait_trace(
    request_id: str, predicate=None, budget_s: float = TRACE_S, what: str = "a trace"
) -> Trace:
    deadline = time.monotonic() + budget_s
    last: Trace | None = None
    while time.monotonic() < deadline:
        last = trace_view(request_id)
        if last is not None and (predicate is None or predicate(last)):
            return last
        time.sleep(1.5)
    seen = (sorted(last.tags), last.metadata) if last else "no trace"
    raise AssertionError(
        f"{what} for request_id {request_id!r} not found within {budget_s:.0f}s ({seen})"
    )


def settled_trace(request_id: str) -> Trace:
    first = wait_trace(request_id)
    time.sleep(SETTLE_S)
    return trace_view(request_id) or first


# ── team-ai environment ──────────────────────────────────────────────────
DEFAULT_ENV = {
    "E2E_GUARD_ENABLED": "true",
    "E2E_GUARD_CONFIG": "{}",
    "E2E_GUARD_TIMEOUT_MS": "800",
    "E2E_GUARD_MAX_PENDING": "3",
    "E2E_LANGFUSE_URL": "http://llm-fake:8099",
}
_applied: dict[str, str] = {}
_restore_registered = False


def _dc_env(env: dict[str, str]) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [apr.dc_wrapper(), "-f", str(OVERLAY), "up", "-d", "--no-deps", "team-ai"],
        check=True, capture_output=True, text=True, timeout=300, env={**os.environ, **env},
    )  # fmt: skip


def _restore() -> None:
    if not _applied:
        return
    try:
        apr.dc("up", "-d", "--no-deps", "team-ai")
        pe.wait_healthy(pe.ai_container(), 120)
    except Exception:  # noqa: BLE001
        pass


def apply_env(**overrides: str) -> None:
    global _restore_registered
    want = {**DEFAULT_ENV, **overrides}
    if _applied == want:
        return
    _dc_env(want)
    pe.wait_healthy(pe.ai_container(), 120)
    _applied.clear()
    _applied.update(want)
    if not _restore_registered:
        atexit.register(_restore)
        _restore_registered = True
    env = apr.ai_env()
    assert env.get("JUDGE_CHAT_MODEL") == f"openai:{GUARD_JUDGE}", (
        "team-ai did not pick up compose/assistant-guard.override.yaml "
        f"(JUDGE_CHAT_MODEL={env.get('JUDGE_CHAT_MODEL')!r})"
    )
    apr.fake_reset()


def guard_config(**features: dict[str, str]) -> str:
    return json.dumps(features, ensure_ascii=False)


# ── Flipt ────────────────────────────────────────────────────────────────
def flipt() -> httpx.Client:
    from config.settings import get_settings

    return httpx.Client(base_url=get_settings().flipt_url.rstrip("/"), timeout=15.0)


def delete_arm_flag() -> None:
    with flipt() as client:
        resp = client.delete(f"/api/v1/namespaces/{FLIPT_NS}/flags/{ARM_FLAG}")
    assert resp.status_code in (200, 204, 404), resp.text


def seed_arm_flag(split: dict[str, float], attachments: dict[str, str] | None = None) -> None:
    attachments = attachments or {}
    delete_arm_flag()
    base = f"/api/v1/namespaces/{FLIPT_NS}"
    with flipt() as client:
        client.post(
            f"{base}/flags",
            json={"key": ARM_FLAG, "name": ARM_FLAG, "type": "VARIANT_FLAG_TYPE", "enabled": True},
        ).raise_for_status()
        ids: dict[str, str] = {}
        for key in split:
            payload: dict[str, Any] = {"key": key, "name": key}
            if key in attachments:
                payload["attachment"] = attachments[key]
            made = client.post(f"{base}/flags/{ARM_FLAG}/variants", json=payload)
            made.raise_for_status()
            ids[key] = made.json()["id"]
        client.post(
            f"{base}/segments",
            json={
                "key": "assistant-everyone",
                "name": "assistant-everyone",
                "matchType": "ALL_MATCH_TYPE",
            },
        )
        rule = client.post(
            f"{base}/flags/{ARM_FLAG}/rules", json={"segmentKey": "assistant-everyone", "rank": 1}
        )
        rule.raise_for_status()
        for key, share in split.items():
            client.post(
                f"{base}/flags/{ARM_FLAG}/rules/{rule.json()['id']}/distributions",
                json={"variantId": ids[key], "rollout": share},
            ).raise_for_status()
    time.sleep(3)


def registered_cleanup(world: World) -> None:
    flag = {"done": False}

    def cleanup() -> None:
        if not flag["done"]:
            flag["done"] = True
            delete_arm_flag()

    world.add_cleanup(cleanup)


# ── metrics ──────────────────────────────────────────────────────────────
_SAMPLE = re.compile(r"^([a-zA-Z_:][\w:]*)(?:\{([^}]*)\})?\s+([-+0-9.eE]+|NaN|\+Inf)$")
_LABEL = re.compile(r'(\w+)="((?:[^"\\]|\\.)*)"')


def scrape_text() -> str:
    port = apr.ai_setting("HTTP_PORT", "8000")
    script = (
        "import urllib.request,sys;"
        f"sys.stdout.write(urllib.request.urlopen('http://127.0.0.1:{port}/metrics',timeout=10).read().decode())"
    )
    out = pe.docker("exec", pe.ai_container(), "python", "-c", script, check=False, timeout=60)
    assert out.returncode == 0, (
        f"could not scrape team-ai /metrics: {(out.stderr or out.stdout)[-300:]}"
    )
    return out.stdout


def sample(text: str, name: str, **labels: str) -> float:
    total = 0.0
    found = False
    for line in text.splitlines():
        m = _SAMPLE.match(line.strip())
        if not m or m.group(1) != name:
            continue
        got = dict(_LABEL.findall(m.group(2) or ""))
        if all(got.get(k) == v for k, v in labels.items()):
            total += float(m.group(3))
            found = True
    return total if found else 0.0


def wait_sample_delta(
    name: str, before: float, delta: float, budget_s: float = 30.0, **labels: str
) -> float:
    deadline = time.monotonic() + budget_s
    now = before
    while time.monotonic() < deadline:
        now = sample(scrape_text(), name, **labels)
        if now - before >= delta:
            return now
        time.sleep(1)
    raise AssertionError(f"{name}{labels} rose by {now - before}, wanted at least {delta}")


def percentile(values: list[float], q: float) -> float:
    ordered = sorted(values)
    return ordered[min(len(ordered) - 1, int(round(q * (len(ordered) - 1))))]


def stack_dir() -> Path:
    return pe.REPO_ROOT


def arms_of(request_ids: list[str], budget_s: float = 120.0) -> dict[str, str]:
    want = set(request_ids)
    found: dict[str, str] = {}
    deadline = time.monotonic() + budget_s
    while time.monotonic() < deadline:
        for row in apr.fake_ingested(""):
            for ev in _events(row["body"]):
                meta = ev.get("metadata") if isinstance(ev.get("metadata"), dict) else {}
                rid = meta.get("request_id")
                if rid in want and meta.get("arm"):
                    found[rid] = str(meta["arm"])
        if want <= set(found):
            return found
        time.sleep(3)
    raise AssertionError(
        f"{len(want - set(found))} of {len(want)} replies have no traced arm after {budget_s:.0f}s"
    )
