"""Steps for frontend/audit_viewer_ui.feature (frontend-audit-viewer, initiative q3-audit-log).

Events are seeded with audit_support.seed_events (explicit created_at, unique target/actor per run).
Rendered rows are located by role (a row that is not the header row), filter inputs by their
GET-form field name (the URL parameter names fixed by the spec).
"""

from __future__ import annotations

import re
import uuid
from datetime import datetime, timedelta, timezone

from playwright.sync_api import Locator, expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from tests.e2e.support import audit_support as aud
from tests.e2e.support.world import World


def _x(world: World) -> dict:
    return world.state.extra


def _url(world: World, **params: str) -> str:
    from urllib.parse import urlencode

    qs = urlencode({k: v for k, v in params.items() if v})
    return f"{world.settings.admin_base_url}/admin/audit" + (f"?{qs}" if qs else "")


def _rows(world: World) -> Locator:
    page = world.page
    return page.get_by_role("row").filter(has_not=page.get_by_role("columnheader"))


def _next_link(world: World) -> Locator:
    return world.page.get_by_role("link", name="Trang sau")


def _wait_table(world: World) -> None:
    expect(world.page.get_by_role("heading", name="Nhật ký kiểm toán")).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


def _submit(world: World, **fields: str) -> None:
    form = world.page.locator("form").filter(has=world.page.get_by_role("button", name="Lọc"))
    for name, value in fields.items():
        form.locator(f'input[name="{name}"]').fill(value)
    form.get_by_role("button", name="Lọc").click()


# ── Givens ───────────────────────────────────────────────────────────────
@given(parsers.parse("{n:d} audit events seeded one second apart for one fresh target"))
def seed_paging(world: World, n: int) -> None:
    ttype, tid = aud.fresh_target()
    base = datetime(2026, 9, 1, 10, 0, 0, tzinfo=timezone.utc)
    aud.seed_events(
        [
            {
                "actor_id": f"e2e-actor-{uuid.uuid4().hex[:8]}",
                "action": "e2e.page",
                "target_type": ttype,
                "target_id": tid,
                "metadata": {"seq": str(i)},
                "created_at": (base + timedelta(seconds=i)).strftime("%Y-%m-%dT%H:%M:%SZ"),
            }
            for i in range(n)
        ]
    )
    _x(world).update(aud_type=ttype, aud_id=tid, aud_n=n)


# ── Whens ────────────────────────────────────────────────────────────────
@when("the visitor opens the audit page")
def open_audit(world: World) -> None:
    world.page.goto(_url(world), wait_until="domcontentloaded")


@when("the admin opens the audit page filtered to that target")
def open_filtered(world: World) -> None:
    x = _x(world)
    world.page.goto(_url(world, target_type=x["aud_type"], target_id=x["aud_id"]))
    _wait_table(world)


@when("the admin follows the next page link")
def follow_next(world: World) -> None:
    _next_link(world).click()
    world.page.wait_for_url(re.compile(r"cursor="), timeout=timeouts.NAVIGATION)
    _wait_table(world)


# ── Thens ────────────────────────────────────────────────────────────────
@then("the audit table shows 20 rows with the newest event first and a next page link")
def page_one(world: World) -> None:
    rows = _rows(world)
    expect(rows).to_have_count(20, timeout=timeouts.NAVIGATION)
    n = _x(world)["aud_n"]
    expect(rows.first).to_contain_text(re.compile(rf"seq=\s*{n - 1}\b"))
    expect(rows.last).to_contain_text(re.compile(rf"seq=\s*{n - 20}\b"))
    expect(_next_link(world)).to_be_visible()


@then("the audit table shows the remaining 5 events and no next page link")
def page_two(world: World) -> None:
    rows = _rows(world)
    expect(rows).to_have_count(5, timeout=timeouts.NAVIGATION)
    expect(rows.first).to_contain_text(re.compile(r"seq=\s*4\b"))
    expect(rows.last).to_contain_text(re.compile(r"seq=\s*0\b"))
    expect(_next_link(world)).to_have_count(0)


@then(parsers.parse('the audit page shows "{text}" and no audit table'))
def forbidden(world: World, text: str) -> None:
    expect(world.page.get_by_text(text).first).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(world.page.get_by_role("table")).to_have_count(0)


@then(parsers.parse('the gateway refuses that buyer the audit log with "{code}"'))
def gateway_refuses_audit_log(world: World, code: str) -> None:
    resp = aud.query_events(world.state.current_user.token, page_size=1)
    assert (resp.status_code, resp.json().get("code")) == (403, code), resp.text
