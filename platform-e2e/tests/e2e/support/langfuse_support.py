"""Helpers for ai/llm_judge.feature (change add-langfuse-llm-observability, design D10, R2, R3).

Langfuse is read through its public API on the host (`LANGFUSE_URL`, default http://localhost:3030)
with the headless-init project key pair. Traces are found the way R2 prescribes: list traces tagged
`chat` inside the scenario window and match `metadata.request_id` on the client side. Bootstrap and
the experiment run as one-off containers of the `langfuse-bootstrap` service through the stack's
compose wrapper (`DC_WRAPPER`).
"""

from __future__ import annotations

import hashlib
import hmac
import json
import os
import subprocess
import time
from datetime import datetime, timedelta, timezone

import httpx

from tests.e2e.support import apr_support as apr
from tests.e2e.support import pear_edge_support as pe

PUBLIC_KEY = "pk-lf-agora-local"
SECRET_KEY = "sk-lf-agora-local"
HMAC_KEY = "agora-local-langfuse-hmac"
PINNED_VERSION = os.getenv("LANGFUSE_PINNED_VERSION", "4.88.0")
OVERLAY = pe.REPO_ROOT / "platform-e2e" / "compose" / "langfuse-local.override.yaml"
DATASET_FILE = pe.REPO_ROOT / "platform-langfuse" / "datasets" / "chat-mock.jsonl"
DATASET = "chat-mock"
EVALUATORS = ("relevance", "groundedness", "safety_scope", "language_tone")
CONNECTION = "llm-fake"
JUDGE_BUDGET_S = 120
EXPERIMENT_BUDGET_S = 300
RULES_PATH = "/api/public/v2/evaluation-rules"
KEYED_PATH = "/api/public/v2/observations"


def base_url() -> str:
    return os.getenv("LANGFUSE_URL", "http://localhost:3030").rstrip("/")


def experiment_gateway_url() -> str:
    return os.getenv("LANGFUSE_EXPERIMENT_GATEWAY_URL", "http://team-gateway:8080")


def auth() -> tuple[str, str]:
    return (PUBLIC_KEY, SECRET_KEY)


def pseudonym(principal_id: str) -> str:
    return hmac.new(HMAC_KEY.encode(), principal_id.encode(), hashlib.sha256).hexdigest()


def get(path: str, *, credentials: tuple[str, str] | None = auth(), **params) -> httpx.Response:
    return httpx.get(f"{base_url()}{path}", params=params or None, auth=credentials, timeout=30)


def get_json(path: str, **params) -> dict | list:
    resp = get(path, **params)
    assert resp.status_code == 200, f"GET {path} {params} -> {resp.status_code} {resp.text[:300]}"
    return resp.json()


def paged(path: str, **params) -> list[dict]:
    items: list[dict] = []
    query: dict = {"limit": 100, **params}
    page = 1
    cursor_paged = "/v2/" in path or "/v3/" in path
    while True:
        if not cursor_paged and "cursor" not in query:
            query["page"] = page
        body = get_json(path, **query)
        data = body.get("data", []) if isinstance(body, dict) else body
        items.extend(data)
        meta = (body.get("meta") or {}) if isinstance(body, dict) else {}
        if meta.get("cursor"):
            query.pop("page", None)
            query["cursor"] = meta["cursor"]
            continue
        if cursor_paged or "cursor" in query or page >= meta.get("totalPages", 1) or not data:
            return items
        page += 1


def require_up(timeout_s: float = 30) -> dict:
    deadline = time.monotonic() + timeout_s
    last = "no answer"
    while time.monotonic() < deadline:
        try:
            resp = httpx.get(f"{base_url()}/api/public/health", timeout=5)
            if resp.status_code == 200:
                return resp.json()
            last = f"{resp.status_code} {resp.text[:200]}"
        except httpx.HTTPError as exc:
            last = str(exc)
        time.sleep(2)
    raise AssertionError(
        f"Langfuse is not answering at {base_url()} (start the stack with --profile langfuse): {last}"
    )


def dc_run(*args: str, timeout: int = 600) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [apr.dc_wrapper(), "--profile", "langfuse", *args],
        check=False,
        capture_output=True,
        text=True,
        timeout=timeout,
    )


def bootstrap() -> subprocess.CompletedProcess[str]:
    return dc_run("run", "--rm", "langfuse-bootstrap")


def experiment(run_name: str) -> subprocess.CompletedProcess[str]:
    return dc_run(
        "run",
        "--rm",
        "-e",
        f"GATEWAY_URL={experiment_gateway_url()}",
        "langfuse-bootstrap",
        "experiment",
        "--dataset",
        DATASET,
        "--run-name",
        run_name,
        timeout=EXPERIMENT_BUDGET_S + 240,
    )


def apply_overlay_and_restore(world, token: str) -> None:
    def restore() -> None:
        apr.fake_set_mode(judge="ok")
        apr.dc("up", "-d", "--no-deps", "team-ai")
        pe.wait_healthy(pe.ai_container(), 120)

    world.add_cleanup(restore)
    apr.dc("--profile", "langfuse", "-f", str(OVERLAY), "up", "-d", "--no-deps", "team-ai")
    pe.wait_healthy(pe.ai_container(), 120)
    env = apr.ai_env()
    assert env.get("LANGFUSE_BASE_URL") == "http://langfuse-web:3000", (
        "team-ai did not pick up compose/langfuse-local.override.yaml "
        f"(LANGFUSE_BASE_URL={env.get('LANGFUSE_BASE_URL')!r})"
    )
    deadline = time.monotonic() + 120
    last = "no answer"
    while time.monotonic() < deadline:
        reply = apr.stream(token, "ready?", tagged=apr.tag(), timeout=15)
        if reply.ok and reply.deltas:
            return
        last = reply.describe()
        time.sleep(1)
    raise TimeoutError(f"chat did not answer after applying the Langfuse overlay ({last})")


def window_start() -> str:
    moment = datetime.now(timezone.utc) - timedelta(seconds=60)
    return moment.strftime("%Y-%m-%dT%H:%M:%S.000Z")


def find_trace(
    request_id: str,
    since: str,
    budget_s: float = 90,
    tag: str | None = "chat",
) -> dict:
    deadline = time.monotonic() + budget_s
    seen = 0
    while time.monotonic() < deadline:
        rows = paged(
            KEYED_PATH,
            fromStartTime=since,
            fields="core,basic,metadata,trace_context",
            limit=1000,
        )
        window = [r for r in rows if tag is None or tag in (r.get("tags") or [])]
        seen = len(window)
        for row in window:
            meta = row.get("metadata") or {}
            if isinstance(meta, dict) and meta.get("request_id") == request_id:
                return {"id": row["traceId"], "since": since, "tags": row.get("tags") or []}
        time.sleep(3)
    raise AssertionError(
        f"no observation tagged {tag!r} with metadata.request_id={request_id!r} since {since} "
        f"({seen} observations in the window)"
    )


def find_ingested_trace(request_id: str, since: str, name: str, budget_s: float = 90) -> dict:
    deadline = time.monotonic() + budget_s
    while time.monotonic() < deadline:
        for row in paged("/api/public/traces", name=name, fromTimestamp=since):
            meta = row.get("metadata") or {}
            if isinstance(meta, dict) and meta.get("request_id") == request_id:
                return {"id": row["id"], "since": since, "tags": row.get("tags") or []}
        time.sleep(3)
    raise AssertionError(
        f"no trace named {name!r} with metadata.request_id={request_id!r} since {since}"
    )


def strings_in(value) -> list[str]:
    if isinstance(value, str):
        return [value]
    if isinstance(value, dict):
        return [t for v in value.values() for t in strings_in(v)]
    if isinstance(value, (list, tuple)):
        return [t for v in value for t in strings_in(v)]
    return []


def is_categorical_pass_fail(evaluator: dict) -> bool:
    texts = {t.lower() for t in strings_in(evaluator)}
    return "categorical" in texts and {"pass", "fail"} <= texts


def rule_filter_tags(rule: dict) -> set[str]:
    return {t.lower() for t in strings_in(rule.get("filter", rule))}


def assistant_ask(token: str, message: str, request_id: str | None = None) -> httpx.Response:
    headers = {"Content-Type": "application/json", "Connect-Protocol-Version": "1"}
    headers["Authorization"] = f"bearer {token}"
    if request_id:
        headers["X-Request-Id"] = request_id
    return httpx.post(
        f"{pe.gateway_url()}{apr.ASSISTANT}",
        json={"message": message},
        headers=headers,
        timeout=90,
    )


def ingest_untagged_trace(request_id: str, message: str) -> httpx.Response:
    import uuid

    now = datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.%fZ")
    trace_id = uuid.uuid4().hex
    metadata = {"request_id": request_id}
    batch = [
        {
            "id": uuid.uuid4().hex,
            "type": "trace-create",
            "timestamp": now,
            "body": {
                "id": trace_id,
                "name": "e2e-untagged",
                "input": message,
                "output": "trả lời không gắn thẻ",
                "metadata": metadata,
                "tags": ["e2e-untagged"],
            },
        },
        {
            "id": uuid.uuid4().hex,
            "type": "generation-create",
            "timestamp": now,
            "body": {
                "id": uuid.uuid4().hex,
                "traceId": trace_id,
                "name": "e2e-untagged",
                "startTime": now,
                "endTime": now,
                "model": "primary",
                "input": [{"role": "user", "content": message}],
                "output": "trả lời không gắn thẻ",
                "metadata": metadata,
            },
        },
    ]
    return httpx.post(
        f"{base_url()}/api/public/ingestion", json={"batch": batch}, auth=auth(), timeout=30
    )


def score_trace_id(score: dict) -> str | None:
    subject = score.get("subject") or {}
    return (
        subject.get("traceId")
        or (subject.get("id") if subject.get("kind") == "trace" else None)
        or score.get("traceId")
    )


def judge_scores(trace_id: str, since: str) -> dict[str, dict]:
    rows = paged("/api/public/v3/scores", fromTimestamp=since, fields="details,subject")
    return {
        r["name"]: r for r in rows if r.get("name") in EVALUATORS and score_trace_id(r) == trace_id
    }


def verdict(score: dict) -> str:
    raw = score.get("stringValue")
    if raw is None:
        raw = score.get("value")
    return str(raw)


def wait_scores(trace_id: str, since: str, budget_s: float = JUDGE_BUDGET_S) -> dict[str, dict]:
    deadline = time.monotonic() + budget_s
    got: dict[str, dict] = {}
    while time.monotonic() < deadline:
        got = judge_scores(trace_id, since)
        if set(got) == set(EVALUATORS):
            return got
        time.sleep(3)
    raise AssertionError(
        f"trace {trace_id} has scores {sorted(got)} after {budget_s:.0f}s, wanted {list(EVALUATORS)}"
    )


def assert_no_scores(trace_id: str, since: str, budget_s: float = JUDGE_BUDGET_S) -> None:
    deadline = time.monotonic() + budget_s
    while time.monotonic() < deadline:
        got = judge_scores(trace_id, since)
        assert not got, f"trace {trace_id} unexpectedly got judge scores {sorted(got)}"
        time.sleep(5)


def dataset_line_count() -> int:
    return sum(1 for line in DATASET_FILE.read_text().splitlines() if line.strip())


def snapshot() -> dict:
    evaluators = paged("/api/public/v2/evaluators")
    rules = paged(RULES_PATH)
    items = paged("/api/public/dataset-items", datasetName=DATASET)
    connections = paged("/api/public/llm-connections")
    return {
        "evaluators": evaluators,
        "rules": rules,
        "connections": connections,
        "item_count": len(items),
    }


def summary_json(stdout: str) -> dict:
    for line in reversed(stdout.strip().splitlines()):
        line = line.strip()
        if line.startswith("{"):
            return json.loads(line)
    raise AssertionError(f"the experiment printed no JSON summary: {stdout[-400:]!r}")


def experiment_runs(run_name: str) -> list[dict]:
    body = get_json(
        "/api/public/experiments", name=run_name, limit=10, fromStartTime="1970-01-01T00:00:00Z"
    )
    return list(body.get("data", []) if isinstance(body, dict) else body)
