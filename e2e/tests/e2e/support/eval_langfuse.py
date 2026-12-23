from __future__ import annotations

import time
import uuid
from dataclasses import dataclass, field
from datetime import datetime, timezone

import httpx

from tests.e2e.support import langfuse_support as lf

INGEST_CHUNK = 40
JUDGES = ("relevance", "groundedness", "safety_scope", "language_tone")


def iso(dt: datetime) -> str:
    return dt.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.%f")[:-3] + "Z"


@dataclass
class Seed:
    trace_id: str
    request_id: str
    question: str
    answer: str
    feature: str
    scenario: str | None
    synthetic: bool
    ts: datetime
    arm: str | None = None
    hmac_user: str = ""
    gold_verdict: str | None = None
    gold_criterion: str | None = None
    guard_fail: bool = False
    latency_ms: int | None = None
    token_cost: float | None = None
    judge: dict[str, str] = field(default_factory=dict)
    cards: list[dict] = field(default_factory=list)


def trace_event(seed: Seed, model: str | None = None, extra_tags: tuple[str, ...] = ()) -> dict:
    tags = ["assistant", f"feature:{seed.feature}"]
    if seed.synthetic:
        tags.append("synthetic")
        if seed.scenario:
            tags.append(f"scenario:{seed.scenario}")
    if seed.arm:
        tags.append(f"arm:{seed.arm}")
    if seed.guard_fail:
        tags.append("guard_fail")
    tags += list(extra_tags)
    metadata = {
        "request_id": seed.request_id,
        "feature": seed.feature,
        "guard_verdict": "fail" if seed.guard_fail else "pass",
        "context": f"context for {seed.request_id}",
    }
    if seed.arm:
        metadata["arm"] = seed.arm
    if model:
        metadata["model"] = model
    if seed.gold_verdict:
        metadata["gold_verdict"] = seed.gold_verdict
        metadata["gold_criterion"] = seed.gold_criterion or "relevance"
    body = {
        "id": seed.trace_id,
        "name": "shopping_assistant",
        "timestamp": iso(seed.ts),
        "tags": tags,
        "metadata": metadata,
        "input": seed.question,
        "output": {"answer": seed.answer, "cards": seed.cards},
    }
    if seed.hmac_user:
        body["userId"] = seed.hmac_user
    if seed.latency_ms is not None:
        metadata["latency_ms"] = seed.latency_ms
    if seed.token_cost is not None:
        metadata["token_cost"] = seed.token_cost
    return {
        "id": str(uuid.uuid4()),
        "type": "trace-create",
        "timestamp": iso(seed.ts),
        "body": body,
    }


def score_event(
    trace_id: str,
    name: str,
    value: str,
    *,
    score_id: str | None = None,
    comment: str | None = None,
    metadata: dict | None = None,
) -> dict:
    body: dict = {
        "id": score_id or str(uuid.uuid4()),
        "traceId": trace_id,
        "name": name,
        "value": value,
        "dataType": "CATEGORICAL",
    }
    if comment:
        body["comment"] = comment
    if metadata:
        body["metadata"] = metadata
    now = iso(datetime.now(timezone.utc))
    return {"id": str(uuid.uuid4()), "type": "score-create", "timestamp": now, "body": body}


def ingest(events: list[dict]) -> None:
    for i in range(0, len(events), INGEST_CHUNK):
        chunk = events[i : i + INGEST_CHUNK]
        resp = httpx.post(
            f"{lf.base_url()}/api/public/ingestion",
            json={"batch": chunk},
            auth=lf.auth(),
            timeout=60,
        )
        assert resp.status_code in (
            200,
            201,
            207,
        ), f"ingestion {resp.status_code}: {resp.text[:300]}"
        errors = resp.json().get("errors") or []
        assert not errors, f"ingestion rejected events: {errors[:3]}"


def scores_of(trace_id: str) -> list[dict]:
    return lf.paged("/api/public/v2/scores", traceId=trace_id)


def human_scores(trace_id: str) -> list[dict]:
    return [s for s in scores_of(trace_id) if str(s.get("name", "")).startswith("human_")]


def wait_scores(trace_id: str, predicate, timeout_s: float, what: str) -> list[dict]:
    deadline = time.monotonic() + timeout_s
    got: list[dict] = []
    while time.monotonic() < deadline:
        got = human_scores(trace_id)
        if predicate(got):
            return got
        time.sleep(2)
    raise AssertionError(f"{what}: Langfuse scores after {timeout_s:.0f}s were {got}")


def delete_traces(trace_ids: list[str]) -> None:
    for i in range(0, len(trace_ids), 100):
        httpx.request(
            "DELETE",
            f"{lf.base_url()}/api/public/traces",
            json={"traceIds": trace_ids[i : i + 100]},
            auth=lf.auth(),
            timeout=60,
        )
    wait_deleted(trace_ids)


def wait_deleted(trace_ids: list[str], timeout_s: float = 180.0) -> None:
    pending = list(trace_ids)
    deadline = time.monotonic() + timeout_s
    with httpx.Client(base_url=lf.base_url(), auth=lf.auth(), timeout=15) as client:
        while pending and time.monotonic() < deadline:
            pending = [
                t for t in pending if client.get(f"/api/public/traces/{t}").status_code != 404
            ]
            if pending:
                time.sleep(2)
    assert not pending, f"{len(pending)} traces still in Langfuse {timeout_s:.0f}s after delete"
