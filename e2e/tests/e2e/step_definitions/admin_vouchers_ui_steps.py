"""Steps for frontend/admin_vouchers_ui.feature (change promotion-admin-vouchers).

Vouchers that are only set-up are created through the gateway; everything the change promises is
asserted on the rendered admin pages (and the buyer checkout for the stopped-voucher text), plus the
stored state read back through the gateway. Fresh accounts per scenario.
"""

from __future__ import annotations

import re
import time
from datetime import datetime, timedelta, timezone

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.pages.admin_vouchers_page import (
    END_LABEL,
    QUOTA_LABEL,
    AdminVouchersPage,
)
from tests.e2e.flows import login_via_api
from tests.e2e.step_definitions.promo_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.promotion_admin_vouchers_steps import *  # noqa: F401,F403
from tests.e2e.support import admin_vouchers_support as av
from tests.e2e.support.world import World


def _st(world: World) -> dict:
    return av.state(world)


def _page(world: World) -> AdminVouchersPage:
    return AdminVouchersPage(world.page)


def _requests(world: World) -> list[str]:
    st = _st(world)
    if "update_requests" not in st:
        st["update_requests"] = []
        world.page.on(
            "request",
            lambda r: (
                st["update_requests"].append(r.url)
                if "VoucherService/UpdateVoucher" in r.url
                else None
            ),
        )
    return st["update_requests"]


def _date_forms(moment: datetime) -> list[str]:
    forms: list[str] = []
    for m in (moment, moment.astimezone()):
        forms += [
            m.strftime("%Y-%m-%d"),
            m.strftime("%d/%m/%Y"),
            f"{m.day}/{m.month}/{m.year}",
            m.strftime("%b %d, %Y"),
            f"{m.strftime('%b')} {m.day}, {m.year}",
            f"{m.day} {m.strftime('%b')} {m.year}",
            m.strftime("%d-%m-%Y"),
        ]
    return forms


# ── Givens ───────────────────────────────────────────────────────────────
@given("an admin is signed in the admin app")
def admin_signed_in(world: World) -> None:
    from src.utils import get_test_data_manager

    login_via_api(world, get_test_data_manager().get_user_by_role("admin"))


@given("the admin has the stop dialog open on that voucher")
def stop_dialog_open(world: World) -> None:
    st = _st(world)
    page = _page(world)
    page.navigate()
    row = page.find_row(st["code"])
    assert row is not None, f"voucher {st['code']} is not listed"
    page.press(row, re.compile(r"^(stop|ngừng voucher)$", re.I))
    expect(page.dialog.first).to_be_visible(timeout=timeouts.DEFAULT)
    st["ui_mode"] = "stop"


@given("the admin opens the detail screen of that voucher")
def open_detail_given(world: World) -> None:
    _open_detail(world)


@when("the admin opens the detail screen of that voucher")
def open_detail_when(world: World) -> None:
    _open_detail(world)


def _open_detail(world: World) -> None:
    page = _page(world)
    page.navigate()
    page.open_detail(_st(world)["code"])


# ── Whens ────────────────────────────────────────────────────────────────
@when("the admin submits the form")
def submit_form(world: World) -> None:
    st = _st(world)
    page = _page(world)
    if st.get("ui_mode") == "stop":
        page.press(page.dialog.first, re.compile(r"^(confirm|stop|yes|xác nhận|ngừng)", re.I))
    else:
        page.submit_form()


@given(parsers.parse("the admin has the edit form filled with quota {quota:d}"))
@when(parsers.parse("the admin has the edit form filled with quota {quota:d}"))
def edit_form_filled(world: World, quota: int) -> None:
    st = _st(world)
    page = _page(world)
    page.navigate()
    page.open_detail(st["code"])
    page.press(page.page, re.compile(r"^(edit|sửa voucher)$", re.I))
    st["sent_end"] = av.iso(days=60)
    page.field(QUOTA_LABEL).first.fill(str(quota))
    page.fill_date(END_LABEL, st["sent_end"])
    st["ui_mode"] = "edit"
    st["ui_quota"] = quota


# ── Thens ────────────────────────────────────────────────────────────────


@then(parsers.parse('after a refresh the voucher row shows status "{status}"'))
def row_status(world: World, status: str) -> None:
    st = _st(world)
    page = _page(world)
    if st.get("ui_mode") == "stop":
        expect(page.dialog).to_have_count(0, timeout=timeouts.NAVIGATION)
    page.navigate()
    row = page.find_row(st["code"])
    assert row is not None, f"voucher {st['code']} is not listed"
    pattern = {"stopped": r"stopped|đã ngừng"}.get(status, status)
    expect(row).to_contain_text(re.compile(pattern, re.I), timeout=timeouts.DEFAULT)


@then("the detail screen shows quota 8 and the new end date")
def detail_shows(world: World) -> None:
    st = _st(world)
    page = _page(world)
    deadline = time.monotonic() + 15
    stored = av.get_voucher(st["admin"], st["code"]) or {}
    while str(stored.get("quota")) != "8" and time.monotonic() < deadline:
        time.sleep(0.5)
        stored = av.get_voucher(st["admin"], st["code"]) or {}
    assert str(stored.get("quota")) == "8", f"stored voucher not updated: {stored}"
    body = page.page.locator("body")
    expect(body).to_contain_text(re.compile(r"(?<!\d)8(?!\d)"), timeout=timeouts.DEFAULT)
    ends = datetime.now(timezone.utc) + timedelta(days=60)
    text = body.inner_text()
    assert any(
        f in text for f in _date_forms(ends)
    ), f"new end date not shown; forms {_date_forms(ends)[:3]}"
