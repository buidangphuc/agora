import json
import os
import re
import struct
import time
import uuid
from collections.abc import Callable
from datetime import UTC, datetime, timedelta

import httpx
from langfuse import propagate_attributes

from langfuse_setup import definitions as d
from langfuse_setup.api import LangfuseApi
from langfuse_setup.errors import StepError

REGISTER = "/platform.identity.v1.AuthService/Register"
LOGIN = "/platform.identity.v1.AuthService/Login"
CHAT_STREAM = "/platform.chat.v1.ChatService/StreamChat"
TEST_PASSWORD = "Sup3r-secret-pass!"
SCORE_WAIT_SECONDS = 300
POLL_SECONDS = 5.0
EPOCH = "1970-01-01T00:00:00Z"


def request_id(run_name: str, item_id: str) -> str:
    return f"exp-{run_name}-{item_id}"


def run_exists(api: LangfuseApi, run_name: str) -> bool:
    step = "run-check"
    experiments = api.request(
        step, "GET", "/api/public/experiments", params={"name": run_name, "limit": 1, "fromStartTime": EPOCH}
    )
    return bool((experiments or {}).get("data"))


def _gateway_post(client: httpx.Client, step: str, path: str, **kwargs) -> httpx.Response:
    try:
        resp = client.post(path, **kwargs)
    except httpx.HTTPError as exc:
        raise StepError(step, f"gateway request failed ({type(exc).__name__})") from None
    return resp


def register_buyer(client: httpx.Client) -> str:
    username = f"exp_buyer_{uuid.uuid4().hex[:10]}"
    body = {
        "username": username,
        "password": TEST_PASSWORD,
        "role": "buyer",
        "termsVersion": os.environ.get("E2E_LEGAL_TERMS_VERSION", "2026-11"),
        "privacyVersion": os.environ.get("E2E_PRIVACY_POLICY_VERSION", "2026-11"),
    }
    resp = _gateway_post(client, "gateway-register", REGISTER, json=body)
    if resp.status_code >= httpx.codes.BAD_REQUEST:
        raise StepError("gateway-register", f"HTTP {resp.status_code}")
    token = ((resp.json() or {}).get("result") or {}).get("token", "")
    if not token:
        raise StepError("gateway-register", "no token returned")
    return token


def _envelope(message: dict) -> bytes:
    payload = json.dumps(message).encode()
    return b"\x00" + struct.pack(">I", len(payload)) + payload


def parse_stream(status: int, headers: httpx.Headers, raw: bytes) -> tuple[str, list[str]]:
    if "application/connect+json" not in headers.get("content-type", ""):
        try:
            return str(json.loads(raw).get("code", f"http_{status}")), []
        except ValueError:
            return ("ok" if status < httpx.codes.BAD_REQUEST else f"http_{status}"), []
    code = "ok"
    deltas: list[str] = []
    pos = 0
    while pos + 5 <= len(raw):
        flags = raw[pos]
        size = struct.unpack(">I", raw[pos + 1 : pos + 5])[0]
        body = raw[pos + 5 : pos + 5 + size]
        pos += 5 + size
        try:
            data = json.loads(body) if body else {}
        except ValueError:
            data = {}
        if flags & 0x02:
            error = data.get("error")
            if error:
                code = str(error.get("code", "unknown"))
        elif data.get("delta"):
            deltas.append(data["delta"])
    return code, deltas


def stream_chat(client: httpx.Client, token: str, message: str, rid: str, session: str) -> str:
    headers = {
        "Content-Type": "application/connect+json",
        "Connect-Protocol-Version": "1",
        "Authorization": f"bearer {token}",
        "X-Request-Id": rid,
    }
    body = _envelope({"sessionId": session, "message": message})
    resp = _gateway_post(client, "chat", CHAT_STREAM, content=body, headers=headers, timeout=60)
    code, deltas = parse_stream(resp.status_code, resp.headers, resp.content)
    if code != "ok" or not deltas:
        raise StepError("chat", f"no reply for {rid} (code {code})")
    return "".join(deltas)


def _score_trace_id(score: dict) -> str | None:
    subject = score.get("subject") or {}
    return (
        subject.get("traceId")
        or (subject.get("id") if subject.get("kind") == "trace" else None)
        or score.get("traceId")
    )


def _verdict(score: dict) -> str | None:
    value = score.get("stringValue")
    if value is None:
        value = score.get("value")
    if isinstance(value, bool):
        return "pass" if value else "fail"
    return value if value in d.VERDICTS else None


def collect_scores(
    api: LangfuseApi,
    trace_ids: set[str],
    since: datetime,
    timeout: float,
    sleep: Callable[[float], None] = time.sleep,
    clock: Callable[[], float] = time.monotonic,
) -> dict[str, dict[str, str]]:
    scores: dict[str, dict[str, str]] = {}
    deadline = clock() + timeout
    while True:
        rows = api.paginate_cursor(
            "scores",
            "/api/public/v3/scores",
            {"fromTimestamp": since.isoformat().replace("+00:00", "Z"), "fields": "details,subject"},
        )
        scores = {}
        for row in rows:
            trace_id = _score_trace_id(row)
            name = row.get("name")
            verdict = _verdict(row)
            if trace_id in trace_ids and name in d.EVALUATOR_NAMES and verdict:
                scores.setdefault(trace_id, {})[name] = verdict
        complete = all(len(scores.get(t, {})) == len(d.EVALUATOR_NAMES) for t in trace_ids)
        if complete or clock() >= deadline:
            return scores
        sleep(POLL_SECONDS)


def summarize(items: int, scores: dict[str, dict[str, str]]) -> dict:
    pass_rates = {}
    for name in d.EVALUATOR_NAMES:
        values = [s[name] for s in scores.values() if name in s]
        pass_rates[name] = round(values.count("pass") / len(values), 4) if values else None
    return {"items": items, "pass_rates": pass_rates}


def run_experiment(
    api: LangfuseApi,
    client,
    gateway: httpx.Client,
    run_name: str,
    sleep: Callable[[float], None] = time.sleep,
    score_wait: float = SCORE_WAIT_SECONDS,
) -> dict:
    if not re.fullmatch(r"[A-Za-z0-9_.-]{1,64}", run_name):
        raise StepError("run-name", "use 1-64 characters from A-Z a-z 0-9 _ . -")
    if run_exists(api, run_name):
        raise StepError("run-check", f"run {run_name!r} already exists; choose a new --run-name")
    try:
        dataset = client.get_dataset(d.DATASET_NAME)
    except Exception as exc:
        raise StepError("dataset", f"cannot load dataset ({type(exc).__name__})") from None
    expected = len(dataset.items)
    started = datetime.now(UTC) - timedelta(seconds=30)
    token = register_buyer(gateway)
    session = f"exp-{run_name}"

    def task(*, item, **kwargs):
        rid = request_id(run_name, item.id)
        with propagate_attributes(metadata={"request_id": rid}, session_id=session):
            return stream_chat(gateway, token, item.input, rid, session)

    try:
        with propagate_attributes(tags=[d.RULE_TAGS[0]]):
            result = dataset.run_experiment(name=run_name, run_name=run_name, task=task, max_concurrency=1)
        client.flush()
    except StepError:
        raise
    except Exception as exc:
        raise StepError("experiment", f"run failed ({type(exc).__name__})") from None
    results = result.item_results
    if len(results) != expected:
        raise StepError("experiment", f"{expected - len(results)} of {expected} item(s) failed")
    trace_ids = {r.trace_id for r in results if r.trace_id}
    if len(trace_ids) != expected:
        raise StepError("experiment", "experiment items carry no trace id")
    scores = collect_scores(api, trace_ids, started, score_wait, sleep)
    incomplete = [t for t in trace_ids if len(scores.get(t, {})) < len(d.EVALUATOR_NAMES)]
    if incomplete:
        raise StepError(
            "scores", f"{len(incomplete)} trace(s) still missing judge scores after {score_wait:.0f}s"
        )
    summary = summarize(expected, scores)
    return {"run_name": run_name, **summary}
