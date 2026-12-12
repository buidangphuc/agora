from __future__ import annotations

import os
import re
import time
import uuid

import httpx

from tests.e2e.support import eval_grpc
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support.edge_tokens import sign_dev_token

LABELING = "/platform.eval.v1.LabelingService"
EVAL_ADMIN = "/platform.eval.v1.EvalAdminService"
FEEDBACK = "/platform.eval.v1.FeedbackService"
ACCOUNT_ADMIN = "/platform.identity.v1.AccountAdminService"
SEARCH = "/platform.search.v1.SearchService"

ADMIN_PROCEDURES = {
    EVAL_ADMIN: [
        "CreateBatch",
        "GetBatchReport",
        "ListLabelerStats",
        "GetJudgeAgreement",
        "ListReviewItems",
        "ResolveReviewItem",
    ],
}

FORGED_SERVICE_HEADERS = {
    "x-principal-id": "service-eval-synth",
    "x-principal-type": "service",
    "x-principal-scopes": "ai:use,eval.run",
}

HOST_PORT_RE = re.compile(
    r"(\d{1,3}(\.\d{1,3}){3})|:\d{4,5}\b|dial tcp|connection refused|team-eval|team-identity|no such host",
    re.I,
)


def eval_container() -> str:
    return os.getenv("EVAL_CONTAINER", "agora-team-eval-svc")


def identity_container() -> str:
    return os.getenv("IDENTITY_CONTAINER", "agora-team-identity-svc")


def labeler_actor(w: s.OicWorld, name: str = "labeler") -> s.Actor:
    sub = f"e2e-egw-{uuid.uuid4().hex[:10]}"
    now = int(time.time())
    token = sign_dev_token(
        {
            "sub": sub,
            "typ": "user",
            "name": "e2e-egw-labeler",
            "scopes": ["eval.label"],
            "iat": now,
            "exp": now + 600,
        }
    )
    actor = s.Actor(sub, token, "labeler", sub)
    w.actors[name] = actor
    return actor


def call(
    w: s.OicWorld,
    actor: s.Actor | None,
    service: str,
    method: str,
    body: dict | None = None,
    headers: dict[str, str] | None = None,
) -> httpx.Response:
    return s.post(w, actor, service, method, body, headers)


def default_body(method: str) -> dict:
    bodies = {
        "NextTask": {},
        "SubmitLabel": {"taskId": "egw-unknown", "verdict": "VERDICT_PASS", "critique": "egw"},
        "CreateBatch": {
            "size": 1,
            "criterion": "relevance",
            "audience": "AUDIENCE_SYNTHETIC",
            "features": ["price"],
        },
        "GetBatchReport": {"batchId": "egw-unknown"},
        "ListLabelerStats": {"pageSize": 1},
        "GetJudgeAgreement": {},
        "ListReviewItems": {"pageSize": 1},
        "ResolveReviewItem": {"itemId": "egw-unknown", "verdict": "VERDICT_PASS", "reason": "egw"},
        "RecordEvalRun": {"runId": "egw-run", "commitSha": "0" * 40, "suite": "egw"},
        "RecordAssistantFeedback": {"requestId": "egw-req", "helpful": True},
        "CreateLabeler": {},
    }
    return bodies[method]


def service_of(method: str) -> str:
    if method in ("NextTask", "SubmitLabel"):
        return LABELING
    if method == "RecordAssistantFeedback":
        return FEEDBACK
    if method == "CreateLabeler":
        return ACCOUNT_ADMIN
    return EVAL_ADMIN


def fresh_username() -> str:
    return f"lbl.{uuid.uuid4().hex[:10]}"


def stop_container(w: s.OicWorld, name: str) -> None:
    stopped = w.data.setdefault("egw_stopped", [])
    if name in stopped:
        return
    pe.docker("stop", name)
    stopped.append(name)


def restore_containers(w: s.OicWorld) -> None:
    for name in list(w.data.get("egw_stopped", [])):
        pe.docker("start", name, check=False)
        pe.wait_healthy(name)
        if name == eval_container():
            deadline = time.monotonic() + 60
            while eval_grpc.health_status() != "SERVING" and time.monotonic() < deadline:
                time.sleep(1)
        w.data["egw_stopped"].remove(name)


def gateway_log_since(since: str) -> str:
    proc = pe.docker("logs", "--since", since, pe.gateway_container(), check=False)
    return proc.stdout + proc.stderr


def utc_now() -> str:
    from datetime import datetime, timezone

    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.%fZ")


def message_of(resp: httpx.Response) -> str:
    try:
        return str(resp.json().get("message", ""))
    except ValueError:
        return resp.text
