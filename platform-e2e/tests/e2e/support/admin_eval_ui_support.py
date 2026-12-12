"""Seeding and probes for admin_eval_labeling_ui.feature (change eval-admin-labeling-ui).

Black box through the gateway (Connect JSON): accounts, batches and assistant review items are
created with the public APIs only, never with direct database access. Every observation of
asynchronous state (team-eval snapshot of assistant traces) is a bounded poll.
"""

from __future__ import annotations

import re
import time
import uuid
from typing import Any

import httpx

from config.settings import get_settings
from src.constants import gateway_endpoints as ep
from tests.e2e.support import langfuse_support as lf
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

ACCOUNT_ADMIN = "/platform.identity.v1.AccountAdminService/"
AUTH = "/platform.identity.v1.AuthService/"
EVAL_ADMIN = "/platform.eval.v1.EvalAdminService/"
LABELING = "/platform.eval.v1.LabelingService/"
FEEDBACK = "/platform.eval.v1.FeedbackService/"
ASSISTANT = "/platform.ai.v1.AIService/ShoppingAssistant"

ONE_TIME_PASSWORD = re.compile(r"^[A-Za-z0-9_-]{22}$")
SEED_TIMEOUT_S = 150.0
POLL_S = 3.0
EVAL_WORDS = ("eval", "label", "judge", "guard", "AI quality", "pass", "fail")
LEAK_KEYS = ("verdict", "source", "arm", "model", "goldVerdict", "guardVerdict", "gold_verdict", "guard_verdict")


def bag(world: World) -> dict[str, Any]:
    return world.state.extra.setdefault("evalui", {})


def labeler_username() -> str:
    return f"lbl-{uuid.uuid4().hex[:12]}"


def whole_word_hits(text: str, words: tuple[str, ...] = EVAL_WORDS) -> list[str]:
    return [w for w in words if re.search(rf"\b{re.escape(w)}\b", text, re.IGNORECASE)]


def admin_token(world: World) -> str:
    from tests.e2e.support import audit_support as aud

    return aud.admin_token(world)


def create_labeler(admin_tok: str, username: str) -> str:
    resp = s.post(ACCOUNT_ADMIN + "CreateLabeler", {"username": username}, admin_tok)
    assert resp.status_code == 200, f"CreateLabeler {resp.status_code}: {resp.text[:300]}"
    password = resp.json()["oneTimePassword"]
    assert ONE_TIME_PASSWORD.match(password), f"unexpected one-time password shape: {len(password)} chars"
    return password


def login(username: str, password: str) -> httpx.Response:
    return s.post(ep.AUTH_LOGIN, {"username": username, "password": password})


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
    assert restricted.get("mustChangePassword") is True, f"first login not restricted: {restricted.keys()}"
    permanent = f"Pw-{uuid.uuid4().hex[:10]}"
    resp = change_password(restricted["token"], one_time, permanent)
    assert resp.status_code == 200, f"ChangePassword {resp.status_code}: {resp.text[:300]}"
    final = login_result(username, permanent)
    assert not final.get("mustChangePassword"), "flag still set after ChangePassword"
    account = {"username": username, "password": permanent, "token": final["token"]}
    bag(world)["labeler"] = account
    return account


def create_synthetic_batch(world: World, size: int = 6) -> str:
    resp = s.post(
        EVAL_ADMIN + "CreateBatch",
        {
            "size": size,
            "criterion": "groundedness",
            "audience": "AUDIENCE_SYNTHETIC",
            "features": ["price", "stock"],
            "goldRatio": 0,
            "repeatRatio": 0,
            "doubleRatio": 0,
        },
        admin_token(world),
    )
    assert resp.status_code == 200, f"CreateBatch {resp.status_code}: {resp.text[:300]}"
    batch_id = resp.json()["batchId"]
    bag(world)["batch_id"] = batch_id
    return batch_id


def next_task(token: str) -> dict[str, Any]:
    resp = s.post(LABELING + "NextTask", {}, token)
    assert resp.status_code == 200, f"NextTask {resp.status_code}: {resp.text[:300]}"
    return resp.json()


def wait_for_tasks(token: str, timeout_s: float = SEED_TIMEOUT_S) -> dict[str, Any]:
    deadline = time.monotonic() + timeout_s
    last: dict[str, Any] = {}
    while time.monotonic() < deadline:
        last = next_task(token)
        if last.get("task"):
            return last
        time.sleep(POLL_S)
    raise AssertionError(f"no labelling task became available for the labeler within {timeout_s}s: {last}")


def seed_review_items(world: World, count: int) -> list[str]:
    """Assistant replies a buyer rated unhelpful, observed as review items through ListReviewItems."""
    tok = admin_token(world)
    buyer = s.buyer_of(world)
    lf.apply_overlay_and_restore(world, buyer.token)
    markers: list[str] = []
    for _ in range(count):
        marker = f"giá áo thun {uuid.uuid4().hex[:8]}"
        reply = s.post(ASSISTANT, {"message": marker}, buyer.token)
        assert reply.status_code == 200, f"ShoppingAssistant {reply.status_code}: {reply.text[:300]}"
        request_id = reply.json()["requestId"]
        deadline = time.monotonic() + SEED_TIMEOUT_S
        while True:
            fb = s.post(FEEDBACK + "RecordAssistantFeedback", {"requestId": request_id, "helpful": False}, buyer.token)
            if fb.status_code != 404 or time.monotonic() > deadline:
                break
            time.sleep(POLL_S)
        assert fb.status_code == 200, f"RecordAssistantFeedback {fb.status_code}: {fb.text[:300]}"
        markers.append(marker)
    deadline = time.monotonic() + SEED_TIMEOUT_S
    while time.monotonic() < deadline:
        items = list_review_items(tok)
        if all(any(m in (i.get("question") or "") for i in items) for m in markers):
            bag(world)["review_markers"] = markers
            return markers
        time.sleep(POLL_S)
    raise AssertionError(f"review items for {markers} never appeared in ListReviewItems")


def list_review_items(token: str) -> list[dict[str, Any]]:
    resp = s.post(EVAL_ADMIN + "ListReviewItems", {"pageSize": 100}, token)
    assert resp.status_code == 200, f"ListReviewItems {resp.status_code}: {resp.text[:300]}"
    return resp.json().get("items") or []


def review_item_present(token: str, marker: str) -> bool:
    return any(marker in (i.get("question") or "") for i in list_review_items(token))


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
