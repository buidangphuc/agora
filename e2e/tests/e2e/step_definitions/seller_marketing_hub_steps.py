"""Steps for seller/seller_marketing_hub.feature (change seller-marketing-hub).

Fixtures are created through the gateway as the owning seller; everything the change promises is
asserted on the rendered hub plus the stored state read back through the gateway. Fresh accounts
per scenario. Server-side RPC arguments are not visible to a browser, so request-shape claims of
the spec stay with the unit tests; here the observable outcome is asserted.
"""

from __future__ import annotations

import re
from datetime import datetime, timedelta

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.pages import SellerMarketingPage
from src.pages.seller_marketing_page import (
    CAMPAIGN_STATES,
)
from tests.e2e.support import admin_campaigns_support as ac
from tests.e2e.support import admin_vouchers_support as av
from tests.e2e.support import audit_support as aud
from tests.e2e.support import seller_marketing_hub_support as sh
from tests.e2e.support.world import World

LIST_WITHIN_MS = 3_000
FLASH_URL = "?tab=flashsale"


def _s(world: World) -> dict:
    return sh.state(world)


def _page(world: World) -> SellerMarketingPage:
    return SellerMarketingPage(world.page)


def _open(world: World, query: str = "") -> None:
    page = _page(world)
    page.goto(f"{page.app_base_url()}{page.path}{query}")


def _seller(world: World) -> None:
    st = _s(world)
    if "token" not in st:
        st["token"], st["id"] = sh.register(world, "seller", "smh_a")


def _other(world: World) -> None:
    st = _s(world)
    if "b_token" not in st:
        st["b_token"], st["b_id"] = sh.register(world, "seller", "smh_b")


def _listing(world: World, who: str = "token") -> tuple[str, str]:
    return sh.make_listing(world, _s(world)[who], "camp")


def _campaign(world: World, who: str, **kw) -> str:
    st = _s(world)
    listing_id, title = sh.make_listing(world, st[who], "camp")
    campaign_id = ac.seller_campaign(st[who], listing_id, **kw)
    st.setdefault("campaigns", {})[campaign_id] = {"listing": listing_id, "title": title}
    return campaign_id


_SCHEDULED = {"starts_in_s": 86400 * 2, "ends_in_s": 86400 * 4}


# ── Givens: accounts ─────────────────────────────────────────────────────
@given("a seller is signed in the seller app")
def seller_signed_in(world: World) -> None:
    _seller(world)
    sh.sign_in(world, _s(world)["token"])


@given(parsers.parse('a seller is signed in the seller app from a browser in "{zone}"'))
def seller_signed_in_from_zone(world: World, zone: str) -> None:
    sh.use_time_zone(world, zone)
    seller_signed_in(world)


@given("an anonymous visitor")
def anonymous(world: World) -> None:
    world.context.clear_cookies()


# ── Givens: vouchers ─────────────────────────────────────────────────────
@given("the seller owns an active shop voucher")
def one_active(world: World) -> None:
    st = _s(world)
    st["code"], st["voucher_id"] = sh.shop_voucher(st["token"], "SMHO")
    st["before_ids"] = {v["id"] for v in sh.my_vouchers(st["token"])}


@given("another seller owns a shop voucher and a platform voucher exists")
def other_voucher_and_platform(world: World) -> None:
    other_voucher(world)
    st = _s(world)
    admin = aud.admin_token(world)
    st["platform_code"] = av.fresh_code("SMHP")
    av.create_voucher(admin, st["platform_code"], scope=av.PLATFORM)


@given("another seller owns a shop voucher")
def other_voucher(world: World) -> None:
    _other(world)
    st = _s(world)
    st["b_code"], st["b_voucher_id"] = sh.shop_voucher(st["b_token"], "SMHB")


# ── Givens: campaigns ────────────────────────────────────────────────────
@given("the seller owns a published listing")
def published_listing(world: World) -> None:
    st = _s(world)
    st["listing"], st["listing_title"] = _listing(world)


@given("the seller owns a scheduled campaign")
def one_scheduled(world: World) -> None:
    st = _s(world)
    st["campaign"] = _campaign(world, "token", **_SCHEDULED)


@given("another seller owns a scheduled campaign")
def other_scheduled(world: World) -> None:
    _other(world)
    st = _s(world)
    st["b_campaign"] = _campaign(world, "b_token", **_SCHEDULED)


@given("the seller is on the seller centre")
def on_centre(world: World) -> None:
    page = _page(world)
    page.goto(f"{page.app_base_url()}/seller")


# ── Whens ────────────────────────────────────────────────────────────────
@when("the seller opens the marketing hub")
@when("the visitor opens the marketing hub")
def opens_hub(world: World) -> None:
    _open(world)


@when(parsers.parse('the seller opens the "Flash sale" tab of the marketing hub'))
def opens_flash(world: World) -> None:
    _open(world, FLASH_URL)


@when(parsers.parse('the seller clicks "{name}" in the seller navigation'))
def clicks_nav(world: World, name: str) -> None:
    link = _page(world).nav_link
    expect(link).to_be_visible(timeout=timeouts.NAVIGATION)
    link.click()


@when("the seller reloads the page")
def reloads(world: World) -> None:
    world.page.reload(wait_until="domcontentloaded")


@when("the seller submits a new voucher with PERCENT 10, quota 100 and a window starting tomorrow")
def submits_voucher(world: World) -> None:
    st = _s(world)
    st["new_code"] = av.fresh_code("GIAM")
    page = _page(world)
    page.fill_voucher_form(st["new_code"], 100, av.iso(days=1), av.iso(days=30))
    page.submit_voucher()


@when("the seller submits a new voucher that starts tomorrow at 08:00")
def submits_voucher_at_eight(world: World) -> None:
    st = _s(world)
    st["new_code"] = av.fresh_code("GIO")
    st["starts"] = (datetime.now(sh.VIETNAM) + timedelta(days=1)).replace(
        hour=8, minute=0, second=0, microsecond=0
    )
    page = _page(world)
    page.fill_voucher_form(
        st["new_code"],
        100,
        st["starts"].strftime("%Y-%m-%dT%H:%M"),
        (st["starts"] + timedelta(days=7)).strftime("%Y-%m-%dT%H:%M"),
    )
    page.submit_voucher()


@when("the seller deactivates the other seller's voucher id through the gateway")
def deactivates_foreign(world: World) -> None:
    st = _s(world)
    st["resp"] = av.gw(st["token"], "DeactivateMyShopVoucher", {"voucherId": st["b_voucher_id"]})


@when("the seller cancels the other seller's campaign id through the gateway")
def cancels_foreign(world: World) -> None:
    st = _s(world)
    st["resp"] = ac.gw(st["token"], "CancelMyCampaign", {"campaignId": st["b_campaign"]})


@when(
    "the seller creates a flash sale for that listing with sale price 50000, cap 10 and a future window"
)
def creates_campaign(world: World) -> None:
    st = _s(world)
    page = _page(world)
    cta = world.page.get_by_role("button", name=re.compile(r"tạo flash sale", re.I)).or_(
        world.page.get_by_role("link", name=re.compile(r"tạo flash sale", re.I))
    )
    if cta.count():
        cta.first.click()
    page.field(r"sản phẩm|listing").fill(st["listing_title"])
    page.picker_options.filter(has_text=st["listing_title"]).first.click()
    page.field(r"giá").fill(str(sh.SALE_PRICE_FORM))
    page.field(r"giới hạn|số lượng|tồn kho|cap").fill("10")
    page.field(r"bắt đầu|start").fill(av.iso(days=1)[:16])
    page.field(r"kết thúc|end").fill(av.iso(days=5)[:16])
    page.submit_campaign()


# ── Thens: access and navigation ─────────────────────────────────────────
@then("the browser is on the marketing hub")
def on_hub(world: World) -> None:
    expect(world.page).to_have_url(
        re.compile(r".*/seller/marketing(\?.*)?$"), timeout=timeouts.NAVIGATION
    )


@then(parsers.parse('the "{label}" tab is selected'))
def tab_selected(world: World, label: str) -> None:
    expect(_page(world).selected_tab(label).first).to_be_visible(timeout=timeouts.NAVIGATION)


@then(parsers.parse('the URL contains "{fragment}"'))
def url_contains(world: World, fragment: str) -> None:
    expect(world.page).to_have_url(re.compile(re.escape(fragment)), timeout=timeouts.NAVIGATION)


# ── Thens: vouchers ──────────────────────────────────────────────────────
@then("the seller's own voucher row is shown")
def own_voucher_row(world: World) -> None:
    expect(_page(world).row(_s(world)["code"])).to_have_count(1, timeout=timeouts.NAVIGATION)


@then("no row for the other seller's or the platform voucher is shown")
def no_foreign_rows(world: World) -> None:
    st = _s(world)
    page = _page(world)
    expect(page.row(st["b_code"])).to_have_count(0)
    expect(page.row(st["platform_code"])).to_have_count(0)


@then("a row for the new voucher with label Sắp diễn ra appears in the list")
def new_voucher_row(world: World) -> None:
    row = _page(world).row(_s(world)["new_code"])
    expect(row).to_have_count(1, timeout=LIST_WITHIN_MS)
    expect(row).to_contain_text(sh.LABEL_SCHEDULED)


@then(
    "the seller's stored vouchers hold exactly one shop-scope voucher with that code and quota 100"
)
def stored_new_voucher(world: World) -> None:
    st = _s(world)
    mine = [v for v in sh.my_vouchers(st["token"]) if v.get("code") == st["new_code"]]
    assert len(mine) == 1, mine
    assert mine[0].get("scope") == av.SHOP and str(mine[0].get("quota")) == "100", mine
    assert mine[0].get("sellerId") == st["id"], mine


@then("the row of the new voucher shows the typed start time")
def row_shows_typed_time(world: World) -> None:
    st = _s(world)
    starts = st["starts"]
    row = _page(world).row(st["new_code"])
    expect(row).to_have_count(1, timeout=timeouts.NAVIGATION)
    expect(row).to_contain_text(f"08:00:00 {starts.day}/{starts.month}/{starts.year}")


@then("the seller's stored voucher starts at 08:00 Vietnam time of that day")
def stored_voucher_start(world: World) -> None:
    st = _s(world)
    mine = [v for v in sh.my_vouchers(st["token"]) if v.get("code") == st["new_code"]]
    assert len(mine) == 1, mine
    assert datetime.fromisoformat(mine[0]["startsAt"]) == st["starts"], mine


@then(parsers.parse('the gateway answers "{code}"'))
def gateway_answers(world: World, code: str) -> None:
    resp = _s(world)["resp"]
    assert av.code_of(resp) == code, f"want {code}: {resp.status_code} {resp.text}"


@then("the other seller's voucher is still active")
def other_voucher_active(world: World) -> None:
    st = _s(world)
    mine = sh.by_id(sh.my_vouchers(st["b_token"]), st["b_voucher_id"])
    assert mine and mine.get("active") and not mine.get("deactivatedAt"), mine


# ── Thens: campaigns ─────────────────────────────────────────────────────
def _title(world: World, campaign_id: str) -> str:
    return _s(world)["campaigns"][campaign_id]["title"]


@then("a campaign row for that listing with label Sắp diễn ra appears in the list")
def new_campaign_row(world: World) -> None:
    row = _page(world).row(_s(world)["listing_title"])
    expect(row).to_have_count(1, timeout=LIST_WITHIN_MS)
    expect(row).to_contain_text(CAMPAIGN_STATES["SCHEDULED"])


@then(
    "the seller's stored campaigns hold exactly one scheduled campaign for that listing with price 50000 and cap 10"
)
def stored_new_campaign(world: World) -> None:
    st = _s(world)
    mine = [c for c in sh.my_campaigns(st["token"]) if c.get("listingId") == st["listing"]]
    assert len(mine) == 1, mine
    assert mine[0]["status"] == ac.SCHEDULED, mine
    assert str(mine[0].get("salePrice")) == str(sh.SALE_PRICE_FORM), mine
    assert str(mine[0].get("stockCap")) == "10", mine


@then('the picker offers the "ao" listing and not the "quan" listing')
def picker_options(world: World) -> None:
    st = _s(world)
    options = _page(world).picker_options
    expect(options.filter(has_text=st["ao_title"])).to_have_count(1, timeout=timeouts.DEFAULT)
    expect(options.filter(has_text=st["quan_title"])).to_have_count(0)


@then("the seller's own campaign row is shown")
def own_campaign_row(world: World) -> None:
    st = _s(world)
    expect(_page(world).row(_title(world, st["campaign"]))).to_have_count(
        1, timeout=timeouts.NAVIGATION
    )


@then("no row for the other seller's campaign is shown")
def no_foreign_campaign(world: World) -> None:
    st = _s(world)
    expect(_page(world).row(_title(world, st["b_campaign"]))).to_have_count(0)


@then("the other seller's campaign is still scheduled")
def other_still_scheduled(world: World) -> None:
    st = _s(world)
    mine = sh.by_id(sh.my_campaigns(st["b_token"]), st["b_campaign"])
    assert mine and mine["status"] == ac.SCHEDULED and not mine.get("cancelledAt"), mine


# ── Buyer app ────────────────────────────────────────────────────────────
# ── Paging and empty states ──────────────────────────────────────────────
