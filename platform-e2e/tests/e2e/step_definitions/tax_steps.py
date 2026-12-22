"""Steps for ai/tag_classifier_taxonomy.feature, black box over team-ai's REST tag routes."""

from __future__ import annotations

import os
import time

import httpx
import pytest
from pytest_bdd import parsers, then, when

from tests.e2e.support import tax_support as tax


@pytest.fixture
def tax_ctx() -> dict:
    return {}


def _ok(r) -> dict:
    assert r.status_code == 200, f"{r.request.url} -> {r.status_code}: {r.text}"
    return r.json()


# ── SPU Level Tag Classification ─────────────────────────────────────────────


# ── Granular SKU Level Hierarchical Classification ───────────────────────────
# ── Candidate Tag Discovery from Raw Batch ───────────────────────────────────
def _listing(i: int, title: str) -> dict:
    return {"listing_id": f"tax-{i}", "title": title, "category_id": "cat-electronics"}


def _explore_batch(watt: int, lone: int | None = None) -> list[dict]:
    items = [
        _listing(1, f"Sạc nhanh GaN công suất {watt}W Anker"),
        _listing(2, f"Củ sạc laptop công suất {watt}W Baseus"),
    ]
    if lone is not None:
        items.append(_listing(3, f"Sạc dự phòng công suất {lone}W Xiaomi"))
    return items


@when(parsers.parse("offline exploration is executed with frequency threshold {min_freq:d}"))
def explore(tax_ctx: dict, min_freq: int) -> None:
    body = {"batch_listings": tax_ctx["batch"], "min_frequency": min_freq, "min_confidence": 0.80}
    tax_ctx["explore"] = _ok(tax.post("/explore", body))


# ── Candidate Tag Promoted to Canonical Filter Facet ─────────────────────────
@when('promotion is executed with target category "cat-electronics" and a bound synonym')
def promote(tax_ctx: dict) -> None:
    tax_ctx["synonym"] = f"sac {tax_ctx['watt']}w"
    body = {
        "tag_slugs": [tax_ctx["slug"]],
        "target_category_id": "cat-electronics",
        "add_synonyms": [tax_ctx["synonym"]],
    }
    tax_ctx["promote"] = _ok(tax.post("/promote", body))


# ── Authorization of the tag routes (change tag-routes-authz) ─────────────────
def _call(tax_ctx: dict, method: str, path: str, body, token) -> object:
    if method == "get":
        return tax.get(token=token)
    return tax.post(path, body, token=token)


@when("an admin principal explores a batch and promotes the discovered candidate")
def admin_flow(tax_ctx: dict) -> None:
    (watt,) = tax.fresh_watts(1)
    tax_ctx.update(watt=watt, slug=tax.slug_for(watt))
    token = tax.admin_token()
    body = {"batch_listings": _explore_batch(watt), "min_frequency": 2, "min_confidence": 0.80}
    tax_ctx["explore_status"] = tax.post("/explore", body, token=token).status_code
    promote_body = {"tag_slugs": [tax_ctx["slug"]], "target_category_id": "cat-electronics"}
    res = tax.post("/promote", promote_body, token=token)
    tax_ctx["promote_status"] = res.status_code
    tax_ctx["promote"] = res.json() if res.status_code == 200 else {}


@then("both answer 200 and the tag is promoted and canonical")
def admin_promoted(tax_ctx: dict) -> None:
    assert (tax_ctx["explore_status"], tax_ctx["promote_status"]) == (200, 200), tax_ctx
    tag = tax_ctx["promote"]["promoted_tags"][0]
    assert tag["slug"] == tax_ctx["slug"] and tag["is_canonical"] is True
    assert tax_ctx["slug"] in {t["slug"] for t in tax.list_tags(status="promoted")}


# ── Persistence across a restart (change tag-taxonomy-persistence) ────────────
AI_CONTAINER = os.getenv("AI_CONTAINER", "agora-team-ai-svc")
RESTART_READY_S = 120.0


def _wait_ready() -> None:
    deadline = time.monotonic() + RESTART_READY_S
    last = "no response"
    while time.monotonic() < deadline:
        try:
            r = tax.get()
            if r.status_code == 200:
                return
            last = f"HTTP {r.status_code}"
        except httpx.HTTPError as exc:
            last = str(exc)
        time.sleep(1)
    raise TimeoutError(f"team-ai not ready within {RESTART_READY_S}s ({last})")
