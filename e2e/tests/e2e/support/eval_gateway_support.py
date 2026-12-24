from __future__ import annotations

import os

import httpx

from tests.e2e.support import oic_order_support as s
from tests.e2e.support import pear_edge_support as pe

LABELING = "/platform.eval.v1.LabelingService"
EVAL_ADMIN = "/platform.eval.v1.EvalAdminService"
FEEDBACK = "/platform.eval.v1.FeedbackService"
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


def identity_container() -> str:
    return os.getenv("IDENTITY_CONTAINER", "agora-identity-1")


def call(
    w: s.OicWorld,
    actor: s.Actor | None,
    service: str,
    method: str,
    body: dict | None = None,
    headers: dict[str, str] | None = None,
) -> httpx.Response:
    return s.post(w, actor, service, method, body, headers)


def stop_container(w: s.OicWorld, name: str) -> None:
    stopped = w.data.setdefault("egw_stopped", [])
    if name in stopped:
        return
    pe.docker("stop", name)
    stopped.append(name)


def message_of(resp: httpx.Response) -> str:
    try:
        return str(resp.json().get("message", ""))
    except ValueError:
        return resp.text
