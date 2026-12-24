"""Steps for seller/seller_marketing_hub.feature (change seller-marketing-hub).

Fixtures are created through the gateway as the owning seller; everything the change promises is
asserted on the rendered hub plus the stored state read back through the gateway. Fresh accounts
per scenario. Server-side RPC arguments are not visible to a browser, so request-shape claims of
the spec stay with the unit tests; here the observable outcome is asserted.
"""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.pages import SellerMarketingPage
from tests.e2e.support import admin_campaigns_support as ac
from tests.e2e.support import admin_vouchers_support as av
from tests.e2e.support import seller_marketing_hub_support as sh
from tests.e2e.support.world import World

LIST_WITHIN_MS = 3_000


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


# ── Givens: accounts ─────────────────────────────────────────────────────
@given("a seller is signed in the seller app")
def seller_signed_in(world: World) -> None:
    _seller(world)
    sh.sign_in(world, _s(world)["token"])


@given("an anonymous visitor")
def anonymous(world: World) -> None:
    world.context.clear_cookies()


# ── Givens: vouchers ─────────────────────────────────────────────────────


@given("another seller owns a shop voucher")
def other_voucher(world: World) -> None:
    _other(world)
    st = _s(world)
    st["b_code"], st["b_voucher_id"] = sh.shop_voucher(st["b_token"], "SMHB")


# ── Givens: campaigns ────────────────────────────────────────────────────


@given("the seller is on the seller centre")
def on_centre(world: World) -> None:
    page = _page(world)
    page.goto(f"{page.app_base_url()}/seller")


# ── Whens ────────────────────────────────────────────────────────────────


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


@when("the seller deactivates the other seller's voucher id through the gateway")
def deactivates_foreign(world: World) -> None:
    st = _s(world)
    st["resp"] = av.gw(st["token"], "DeactivateMyShopVoucher", {"voucherId": st["b_voucher_id"]})


# ── Thens: access and navigation ─────────────────────────────────────────
@then("the browser is on the marketing hub")
def on_hub(world: World) -> None:
    expect(world.page).to_have_url(
        re.compile(r".*/seller/marketing(\?.*)?$"), timeout=timeouts.NAVIGATION
    )


@then(parsers.parse('the "{label}" tab is selected'))
def tab_selected(world: World, label: str) -> None:
    expect(_page(world).selected_tab(label).first).to_be_visible(timeout=timeouts.NAVIGATION)


# ── Thens: vouchers ──────────────────────────────────────────────────────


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


@then('the picker offers the "ao" listing and not the "quan" listing')
def picker_options(world: World) -> None:
    st = _s(world)
    options = _page(world).picker_options
    expect(options.filter(has_text=st["ao_title"])).to_have_count(1, timeout=timeouts.DEFAULT)
    expect(options.filter(has_text=st["quan_title"])).to_have_count(0)


# ── Buyer app ────────────────────────────────────────────────────────────
# ── Paging and empty states ──────────────────────────────────────────────
