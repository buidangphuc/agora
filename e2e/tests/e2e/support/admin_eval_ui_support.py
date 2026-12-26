"""Seeding and probes for admin_eval_labeling_ui.feature (change eval-admin-labeling-ui).

Black box through the gateway (Connect JSON): accounts, batches and assistant review items are
created with the public APIs only. The assistant traces a batch draws from are seeded once by the
environment.
"""

from __future__ import annotations

import re
import uuid
from typing import Any

import httpx

from config.settings import get_settings
from src.constants import gateway_endpoints as ep
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

ACCOUNT_ADMIN = "/platform.identity.v1.AccountAdminService/"
AUTH = "/platform.identity.v1.AuthService/"
EVAL_ADMIN = "/platform.eval.v1.EvalAdminService/"
LABELING = "/platform.eval.v1.LabelingService/"
FEEDBACK = "/platform.eval.v1.FeedbackService/"
ASSISTANT = "/platform.ai.v1.AIService/ShoppingAssistant"

ONE_TIME_PASSWORD = re.compile(r"^[A-Za-z0-9_-]{22}$")
# One task to reach the batch, one to label in the browser, one to see after it.
BATCH_SIZE = 3
MAX_OLDER_TASKS = 1000
LEAK_KEYS = (
    "verdict",
    "source",
    "arm",
    "model",
    "goldVerdict",
    "guardVerdict",
    "gold_verdict",
    "guard_verdict",
)


def bag(world: World) -> dict[str, Any]:
    return world.state.extra.setdefault("evalui", {})


def labeler_username() -> str:
    return f"lbl-{uuid.uuid4().hex[:12]}@example.com"


def admin_token(world: World) -> str:
    from tests.e2e.support import audit_support as aud

    return aud.admin_token(world)


def create_labeler(admin_tok: str, username: str) -> str:
    resp = s.post(ACCOUNT_ADMIN + "CreateLabeler", {"identifier": username}, admin_tok)
    assert resp.status_code == 200, f"CreateLabeler {resp.status_code}: {resp.text[:300]}"
    password = resp.json()["oneTimePassword"]
    assert ONE_TIME_PASSWORD.match(
        password
    ), f"unexpected one-time password shape: {len(password)} chars"
    return password


def login(username: str, password: str) -> httpx.Response:
    return s.post(ep.AUTH_LOGIN, {"identifier": username, "password": password})


def login_result(username: str, password: str) -> dict[str, Any]:
    resp = login(username, password)
    assert resp.status_code == 200, f"Login {resp.status_code}: {resp.text[:300]}"
    return resp.json().get("result") or {}


def user_id_of(token: str) -> str:
    return s.subject(token)


def change_password(token: str, old: str, new: str) -> httpx.Response:
    return s.post(
        AUTH + "ChangePassword",
        {"userId": user_id_of(token), "oldPassword": old, "newPassword": new},
        token,
    )


def permanent_labeler(world: World) -> dict[str, str]:
    """A labeler whose one-time password was already replaced, so login lands on /label."""
    tok = admin_token(world)
    username = labeler_username()
    one_time = create_labeler(tok, username)
    restricted = login_result(username, one_time)
    assert (
        restricted.get("mustChangePassword") is True
    ), f"first login not restricted: {restricted.keys()}"
    permanent = f"Pw-{uuid.uuid4().hex[:10]}"
    resp = change_password(restricted["token"], one_time, permanent)
    assert resp.status_code == 200, f"ChangePassword {resp.status_code}: {resp.text[:300]}"
    final = login_result(username, permanent)
    assert not final.get("mustChangePassword"), "flag still set after ChangePassword"
    account = {"username": username, "password": permanent, "token": final["token"]}
    bag(world)["labeler"] = account
    return account


def create_synthetic_batch(world: World) -> str:
    """A batch over the synthetic assistant traces that the environment was seeded with."""
    resp = s.post(
        EVAL_ADMIN + "CreateBatch",
        {
            "size": BATCH_SIZE,
            "criterion": "groundedness",
            "audience": "AUDIENCE_SYNTHETIC",
            "goldRatio": 0,
            "repeatRatio": 0,
            "doubleRatio": 0,
        },
        admin_token(world),
    )
    assert resp.status_code == 200, f"CreateBatch {resp.status_code}: {resp.text[:300]}"
    batch_id = resp.json()["batchId"]
    size = int(batch_report(world, batch_id).get("size", 0))
    assert size == BATCH_SIZE, (
        f"the batch holds {size} of {BATCH_SIZE} tasks: eval has too few snapshots of synthetic "
        "assistant traces, seed them in the Langfuse of this environment"
    )
    bag(world)["batch_id"] = batch_id
    return batch_id


def batch_report(world: World, batch_id: str) -> dict[str, Any]:
    resp = s.post(EVAL_ADMIN + "GetBatchReport", {"batchId": batch_id}, admin_token(world))
    assert resp.status_code == 200, f"GetBatchReport {resp.status_code}: {resp.text[:300]}"
    return resp.json()


def ordinary_done(world: World) -> int:
    return int(batch_report(world, bag(world)["batch_id"]).get("ordinaryDone", 0))


def next_task(token: str) -> dict[str, Any]:
    resp = s.post(LABELING + "NextTask", {}, token)
    assert resp.status_code == 200, f"NextTask {resp.status_code}: {resp.text[:300]}"
    task = resp.json().get("task")
    assert task, "the labeler has no task left"
    return task


def reach_the_batch(world: World, token: str) -> dict[str, Any]:
    """Answer tasks until the labeler is inside the new batch; returns the task served next.

    A new labeler is served every open batch, the oldest first, and a task does not name its batch:
    the report of the new batch tells when the older ones are done.
    """
    for _ in range(MAX_OLDER_TASKS):
        if ordinary_done(world):
            return next_task(token)
        body = {"taskId": next_task(token)["taskId"], "verdict": "VERDICT_PASS"}
        resp = s.post(LABELING + "SubmitLabel", body, token)
        assert resp.status_code == 200, f"SubmitLabel {resp.status_code}: {resp.text[:300]}"
    raise AssertionError(f"more than {MAX_OLDER_TASKS} tasks of older batches are open")


def browser_state(page, context) -> dict[str, str]:
    return {
        "url": page.url,
        "cookies": " ".join(f"{c['name']}={c['value']}" for c in context.cookies()),
        "localStorage": page.evaluate("JSON.stringify(Object.entries(window.localStorage))"),
        "sessionStorage": page.evaluate("JSON.stringify(Object.entries(window.sessionStorage))"),
        "text": page.locator("body").inner_text(),
    }


def get_settings_admin_base() -> str:
    return get_settings().admin_base_url.rstrip("/")
