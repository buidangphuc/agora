"""Steps for modelserve/model_serving.feature (change add-platform-modelserve)."""

from __future__ import annotations

import time
from concurrent.futures import ThreadPoolExecutor

import httpx
import pytest
from pytest_bdd import parsers, then, when

from tests.e2e.support import ms_support as ms
from tests.e2e.support.world import World


@pytest.fixture
def mctx() -> dict:
    return {}


# ── embeddings ───────────────────────────────────────────────────────────
@when(
    parsers.parse(
        'a client posts "{path}" to the router with two unique texts under the key "texts"'
    )
)
def post_two_texts(mctx: dict, path: str) -> None:
    mctx["texts"] = [f"apple {ms.uid()}", f"banana {ms.uid()}"]
    mctx["resp"] = ms.router_post(path, {"texts": mctx["texts"]})


@then(
    "the router answers 200 with embeddings that pass the team-ai vector validation at dimension 384"
)
def embeddings_conform(mctx: dict) -> None:
    resp = mctx["resp"]
    assert resp.status_code == 200, f"{resp.status_code}: {resp.text[:300]}"
    ms.conforms_to_team_ai_parser(resp.json(), count=len(mctx["texts"]))


# ── cache ────────────────────────────────────────────────────────────────
# ── proxying ─────────────────────────────────────────────────────────────


# ── backpressure ─────────────────────────────────────────────────────────
@when("40 slow embedding requests arrive at the router at the same moment")
def flood(mctx: dict) -> None:
    # A router restarted by an earlier destructive scenario answers /healthz before its published
    # port takes a burst of new connections: settle on a few sequential embeds first, so the flood
    # measures admission control rather than the restart.
    streak, deadline = 0, time.monotonic() + 60
    while streak < 5 and time.monotonic() < deadline:
        try:
            ok = ms.router_post("/embed", {"texts": [f"warm {ms.uid()}"]}, timeout=10.0).is_success
        except httpx.HTTPError:
            ok = False
        streak = streak + 1 if ok else 0
        time.sleep(0.2)

    def one(i: int) -> tuple[int, str | None]:
        text = f"slow {i} {ms.uid()} [[fake delay=2500]]"
        try:
            r = httpx.post(ms.router_url() + "/embed", json={"texts": [text]}, timeout=60.0)
        except httpx.HTTPError as exc:  # pragma: no cover - surfaced by the assertions below
            return -1, f"{type(exc).__name__}: {exc}"
        return r.status_code, r.headers.get("retry-after")

    with ThreadPoolExecutor(max_workers=40) as pool:
        mctx["results"] = list(pool.map(one, range(40)))


@then("the router serves a normal request once the load has drained")
def drained(mctx: dict, world: World) -> None:
    deadline = time.monotonic() + 30
    last = None
    while time.monotonic() < deadline:
        last = ms.router_post("/embed", {"texts": [f"after the flood {ms.uid()}"]})
        if last.status_code == 200:
            return
        time.sleep(1)
    raise AssertionError(f"the router did not recover: {last.status_code} {last.text[:200]}")
