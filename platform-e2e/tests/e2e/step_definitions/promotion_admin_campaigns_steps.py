"""Steps for promo/promotion_admin_campaigns.feature (change promotion-admin-campaigns).

Black box through the gateway (Connect JSON); hold RPCs use the service principal over grpcurl.
Stored state is read back with ListCampaigns and the audit log with QueryAuditLog. The two UI
scenarios drive the admin app in the browser.
"""

from __future__ import annotations

import re
from datetime import datetime

import httpx
from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.pages.admin_campaigns_page import AdminCampaignsPage
from src.utils import data as fake
from tests.e2e.flows import login_via_api
from tests.e2e.support import admin_campaigns_support as ac
from tests.e2e.support import audit_support as aud
from tests.e2e.support import flash_hold_support as fh
from tests.e2e.support.world import World

_KEY = re.compile(r"idempotency_?key\W+([A-Za-z0-9_-]{8,64})", re.I)
_SNAPSHOT_KEYS = ("salePrice", "stockCap", "startsAt", "endsAt", "status", "cancelledAt")


def _x(world: World) -> dict:
    return ac.state(world)


def _ts(value: str | None) -> int | None:
    if not value:
        return None
    return int(datetime.fromisoformat(value.replace("Z", "+00:00")).timestamp())


def _snapshot(campaign: dict) -> dict:
    snap = {k: campaign.get(k) for k in _SNAPSHOT_KEYS}
    for key in ("startsAt", "endsAt", "cancelledAt"):
        snap[key] = _ts(snap[key])
    snap["salePrice"] = str(snap["salePrice"])
    snap["stockCap"] = str(snap["stockCap"])
    return snap


def _stored(world: World, campaign_id: str) -> dict:
    campaign = ac.find(_x(world)["admin"], campaign_id)
    assert campaign is not None, f"campaign {campaign_id} is not in the admin list"
    return campaign


def _last(world: World) -> httpx.Response:
    return _x(world)["resp"]


def _record(world: World, resp: httpx.Response) -> httpx.Response:
    _x(world)["resp"] = resp
    return resp


def _new_listing(world: World) -> str:
    return ac.make_listing(world, _x(world)["seller"])


# ── Givens ───────────────────────────────────────────────────────────────
@given("the seeded admin for the campaign admin checks")
def seeded_admin(world: World) -> None:
    st = _x(world)
    st["admin"] = aud.admin_token(world)
    st["admin_id"] = ac.av.vs.token_sub(st["admin"])


@given("a seller with a published listing for the campaign admin checks")
def seller_with_listing(world: World) -> None:
    st = _x(world)
    st["seller"] = world.service_factory.auth.register(
        fake.unique_username("ac_seller"), world.settings.seed_password, "seller"
    )
    st["listing"] = ac.make_listing(world, st["seller"])


@given("an active campaign on the listing")
def active_campaign(world: World) -> None:
    st = _x(world)
    st["campaign"] = ac.seller_campaign(st["seller"], st["listing"])


@given(parsers.parse("an active campaign on the listing with stock cap {cap:d}"))
def active_campaign_cap(world: World, cap: int) -> None:
    st = _x(world)
    st["campaign"] = ac.seller_campaign(st["seller"], st["listing"], stock_cap=cap)


@given(parsers.parse("{sold:d} units of the campaign are sold and {held:d} unit is held"))
def sold_and_held(world: World, sold: int, held: int) -> None:
    st = _x(world)
    base = (st["campaign"], st["listing"])
    rid = f"ac-sold-{fake.unique_username('r')}"
    code, body = fh.reserve(rid, *base, sold, ac.SALE_PRICE)
    assert code == "ok" and body.get("reserved"), f"seed reserve refused: {code} {body}"
    code, body = fh.commit(rid)
    assert code == "ok" and body.get("committed"), f"seed commit failed: {code} {body}"
    hold = f"ac-held-{fake.unique_username('r')}"
    code, body = fh.reserve(hold, *base, held, ac.SALE_PRICE)
    assert code == "ok" and body.get("reserved"), f"seed hold refused: {code} {body}"
    st["held"] = hold


# ── Whens ────────────────────────────────────────────────────────────────


@when("the admin cancels the campaign successfully")
def admin_cancels_ok(world: World) -> None:
    st = _x(world)
    resp = _record(world, ac.gw(st["admin"], "CancelCampaign", {"campaignId": st["campaign"]}))
    assert resp.status_code == 200, f"CancelCampaign {resp.status_code}: {resp.text}"


def _flash_active(world: World) -> bool:
    resp = ac.gw(None, "GetActiveFlashSale", {"listingId": _x(world)["listing"]})
    assert resp.status_code == 200, f"GetActiveFlashSale {resp.status_code}: {resp.text}"
    return bool(resp.json().get("active"))


@given("the listing reads an active flash sale")
def listing_flash_active(world: World) -> None:
    assert _flash_active(world)


@then("the listing reads no active flash sale")
def listing_flash_inactive(world: World) -> None:
    assert not _flash_active(world)


@when(parsers.parse("a buyer tries to reserve {qty:d} unit of the campaign"))
def buyer_reserves(world: World, qty: int) -> None:
    st = _x(world)
    st["reserve"] = fh.reserve(
        f"ac-new-{fake.unique_username('r')}", st["campaign"], st["listing"], qty, ac.SALE_PRICE
    )


@when("the held unit is committed")
def commit_held(world: World) -> None:
    _x(world)["commit"] = fh.commit(_x(world)["held"])


# ── Thens ────────────────────────────────────────────────────────────────


@then(parsers.parse('the campaign is still "{status}"'))
def campaign_still(world: World, status: str) -> None:
    st = _x(world)
    assert _stored(world, st["campaign"]).get("status") == status


@then(parsers.parse('the new reserve is refused with reason "{reason}"'))
def reserve_refused(world: World, reason: str) -> None:
    code, body = _x(world)["reserve"]
    assert code == "ok" and not body.get("reserved"), (code, body)
    assert body.get("reason") == reason, body


@then("the commit of the held unit succeeds")
def commit_ok(world: World) -> None:
    code, body = _x(world)["commit"]
    assert code == "ok" and body.get("committed"), (code, body)


@then(parsers.parse('the campaign shows status "{status}" and stock_sold {sold:d}'))
def campaign_sold(world: World, status: str, sold: int) -> None:
    campaign = _stored(world, _x(world)["campaign"])
    assert campaign.get("status") == status, campaign
    assert int(campaign.get("stockSold", 0) or 0) == sold, campaign


# ── Admin app (browser) ──────────────────────────────────────────────────
def _page(world: World) -> AdminCampaignsPage:
    return AdminCampaignsPage(world.page)


@given("an admin is signed in the admin app for the campaign checks")
def ui_signed_in(world: World) -> None:
    from src.utils import get_test_data_manager

    login_via_api(world, get_test_data_manager().get_user_by_role("admin"))


@given("the admin has opened the campaign list screen")
def ui_open_list(world: World) -> None:
    page = _page(world)
    page.navigate()
    page.wait_loaded()


@when(
    parsers.parse('the admin picks the filter "{status}" and confirms cancel on the campaign row')
)
def ui_cancel(world: World, status: str) -> None:
    st = _x(world)
    page = _page(world)
    page.choose_filter(status)
    row = page.find_row(st["listing"], st["campaign"])
    assert row is not None, "the active campaign is not listed under the active filter"
    page.cancel_row(row)


@then("the row shows status cancelled")
def ui_row_cancelled(world: World) -> None:
    st = _x(world)
    page = _page(world)
    page.choose_filter("all")
    row = page.find_row(st["listing"], st["campaign"])
    assert row is not None, "the campaign row is gone from the unfiltered list"
    expect(row).to_contain_text(
        re.compile(r"cancelled|đã h(ủy|uỷ)", re.I), timeout=timeouts.DEFAULT
    )


@then("the active filter no longer lists the campaign")
def ui_not_active(world: World) -> None:
    st = _x(world)
    page = _page(world)
    page.choose_filter("active")
    page.page.wait_for_load_state("networkidle")
    expect(page.row_of(st["listing"], st["campaign"])).to_have_count(0, timeout=timeouts.DEFAULT)


@then(parsers.parse('the stored campaign is "{status}"'))
def stored_campaign(world: World, status: str) -> None:
    campaign_still(world, status)
