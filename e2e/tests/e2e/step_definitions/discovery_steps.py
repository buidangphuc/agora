"""Steps for the ui-phase-discovery change: home, search and vouchers (`/`, `/search`, `/vouchers`).

Scenario names in the feature files echo the spec scenarios of
openspec/changes/ui-phase-discovery so `make spec-check` can match them. Seeding goes
through the gateway API; assertions use the page objects (role / testid locators).
These need the local stack (frontend + gateway + search index), so the matching
FEATURES.yaml entries stay `planned` until they have been run green.
"""

from __future__ import annotations

import re
import time
import uuid

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from config.settings import get_settings
from src.api.services import BaseService
from src.constants import PageName, timeouts
from src.constants import gateway_endpoints as ep
from src.core.base_page import goto_streamed
from src.models import Listing, User
from src.pages import HomePage, SearchPage, VouchersPage
from src.utils import data as fake
from src.utils import get_test_data_manager
from tests.e2e.flows import login_via_api
from tests.e2e.support.world import World

SETTINGS = get_settings()

_INDEX_WAIT_SECONDS = 60
_MOBILE = {"width": 375, "height": 812}


# ── helpers ──────────────────────────────────────────────────────────────
def _search(world: World) -> SearchPage:
    return world.get_page(PageName.SEARCH)  # type: ignore[return-value]


def _data_layer_events(world: World, name: str) -> list[dict]:
    events = world.page.evaluate("() => (window.dataLayer || []).filter(e => e && e.event)")
    return [e for e in events if e.get("event") == name]


def _seed_indexed_listings(world: World, count: int, prefix: str) -> str:
    """Publish `count` listings under one unique keyword and wait for the search index."""
    sf = world.service_factory
    keyword = f"{prefix}{uuid.uuid4().hex[:10]}"
    seller_name = fake.unique_username("disc_seller")
    seller_token = sf.auth.register(seller_name, SETTINGS.seed_password, "seller")
    sf.set_token(seller_token)
    for i in range(count):
        sf.listing.create_listing(
            Listing(
                title=f"{keyword} sản phẩm {i}",
                category_id="cat-electronics",
                price=100_000 + i * 1_000,
                stock=100,
                status="published",
                description="Sản phẩm seed tự động cho Discovery E2E.",
            )
        )
    world.state.seeded_seller = User(
        username=seller_name, password=SETTINGS.seed_password, role="seller", token=seller_token
    )
    read_model = BaseService(token=None)
    deadline = time.time() + _INDEX_WAIT_SECONDS
    hits = 0
    try:
        while time.time() < deadline:
            resp = read_model.post(ep.SEARCH_LISTINGS, {"query": keyword})
            # `hits` is only the first page (the backend page size is below the seeded count),
            # so count through the page total.
            hits = int((resp.get("page") or {}).get("total") or len(resp.get("hits") or []))
            if hits >= count:
                break
            time.sleep(2)
    finally:
        read_model.close()
    assert hits >= count, f"only {hits}/{count} listings indexed for {keyword!r}"
    login_via_api(world, User(fake.unique_username("disc_buyer"), SETTINGS.seed_password, "buyer"))
    world.state.extra["disc_keyword"] = keyword
    return keyword


# ── home ─────────────────────────────────────────────────────────────────
@when("the visitor activates the first category on the home grid")
def activate_first_category(world: World) -> None:
    home: HomePage = world.get_page(PageName.HOME)  # type: ignore[assignment]
    link = home.category_links.first
    expect(link).to_be_visible(timeout=timeouts.NAVIGATION)
    world.state.extra["category_href"] = link.get_attribute("href")
    link.click()


@then("the browser navigates to the search page filtered by that category")
def navigated_to_category(world: World) -> None:
    expected = world.state.extra["category_href"]
    assert expected and expected.startswith("/search?category="), expected
    expect(world.page).to_have_url(re.compile(re.escape(expected)), timeout=timeouts.NAVIGATION)


@then("the home page settles without layout shift")
def home_has_no_layout_shift(world: World) -> None:
    home: HomePage = world.get_page(PageName.HOME)  # type: ignore[assignment]
    expect(home.hero_cta).to_be_visible(timeout=timeouts.DEFAULT)
    expect(home.listing_links.first).to_be_visible(timeout=timeouts.NAVIGATION)
    cls = world.page.evaluate("""() => new Promise((resolve) => {
            let total = 0;
            new PerformanceObserver((list) => {
                for (const e of list.getEntries()) if (!e.hadRecentInput) total += e.value;
            }).observe({ type: 'layout-shift', buffered: true });
            setTimeout(() => resolve(total), 1500);
        })""")
    assert cls < 0.01, f"cumulative layout shift {cls} after the skeletons were replaced"


# ── search: URL state, tags, sort, pagination, states ────────────────────
@then("opening the same search URL in a new tab shows the same selected facet")
def same_url_same_state(world: World) -> None:
    key = world.state.extra["selected_price_key"]
    other = world.context.new_page()
    try:
        other.goto(world.page.url, wait_until="domcontentloaded")
        selected = other.get_by_role("main").locator(
            f'[data-testid="facet-bucket"][data-key="{key}"]'
        )
        expect(selected).to_have_attribute("data-active", "true", timeout=timeouts.NAVIGATION)
    finally:
        other.close()


# ── search: mobile filters (375px) ───────────────────────────────────────
@given("the viewport is a 375px wide phone")
def phone_viewport(world: World) -> None:
    world.page.set_viewport_size(_MOBILE)


@when("the buyer opens the search results with two filters active")
def open_results_two_filters(world: World) -> None:
    keyword = world.state.extra["facet_keyword"]
    search = _search(world)
    goto_streamed(
        world.page,
        f"{search.url()}?q={keyword}&category=cat-electronics&minPrice=1000",
    )
    expect(search.filter_button).to_be_visible(timeout=timeouts.NAVIGATION)


@when("the buyer taps the Bộ lọc button")
def tap_filter_button(world: World) -> None:
    _search(world).filter_button.click()


@then("a Drawer opens with the filters and focus moves into it")
def drawer_open_focus(world: World) -> None:
    drawer = _search(world).filter_drawer
    expect(drawer).to_be_visible(timeout=timeouts.DEFAULT)
    expect(drawer.get_by_text("Khoảng giá")).to_be_visible()
    world.page.wait_for_function(
        "d => d.contains(document.activeElement)",
        arg=drawer.element_handle(),
        timeout=timeouts.DEFAULT,
    )


@when("the buyer presses Escape")
def press_escape(world: World) -> None:
    world.page.keyboard.press("Escape")


@then("the Drawer closes and focus returns to the Bộ lọc button")
def drawer_closed_focus_returns(world: World) -> None:
    search = _search(world)
    expect(search.filter_drawer).to_have_count(0, timeout=timeouts.DEFAULT)
    expect(search.filter_button).to_be_focused()


@then("the page has no horizontal scroll")
def no_horizontal_scroll(world: World) -> None:
    overflow = world.page.evaluate(
        "() => document.documentElement.scrollWidth - document.documentElement.clientWidth"
    )
    assert overflow <= 0, f"page overflows horizontally by {overflow}px"


@then("every product card is laid out in two columns")
def two_columns(world: World) -> None:
    expect(_search(world).results_wrapper).to_be_visible()
    columns = world.page.evaluate("""() => {
            const grid = document.querySelector('[data-testid="search-results"] .grid');
            return grid ? getComputedStyle(grid).gridTemplateColumns.split(' ').length : 0;
        }""")
    assert columns == 2, f"expected 2 grid columns at 375px, got {columns}"


# ── vouchers ─────────────────────────────────────────────────────────────
@given("a voucher has been seeded via the gateway")
def voucher_seeded(world: World) -> None:
    sf = world.service_factory
    # Platform vouchers need the `admin` scope; use the seeded admin (the identity service
    # EnsureAdmin). Token only — the scenario's own session/cookie is left untouched.
    admin = get_test_data_manager().get_user_by_role("admin")
    token = sf.auth.login(admin.username, admin.password)
    code = f"E2E{uuid.uuid4().hex[:8].upper()}"
    api = BaseService(token=token)
    try:
        resp = api.post(
            "/platform.promotion.v1.VoucherService/CreateVoucher",
            {
                "code": code,
                # /vouchers lists the platform-scoped vouchers (ListVouchers with no seller id).
                "scope": "VOUCHER_SCOPE_PLATFORM",
                "discountType": "DISCOUNT_TYPE_PERCENT",
                "discountValue": "10",
                "minSpend": "0",
                "maxDiscount": "50000",
                "quota": "100",
                "startsAt": "2026-01-01T00:00:00Z",
                "endsAt": "2027-12-31T23:59:59Z",
            },
        )
    finally:
        api.close()
    assert (resp.get("voucher") or {}).get("code") == code, f"CreateVoucher failed: {resp}"
    world.state.extra["voucher_code"] = code


@then("the vouchers hub lists the seeded voucher")
def hub_lists_seeded_voucher(world: World) -> None:
    page: VouchersPage = world.get_page(PageName.VOUCHERS)  # type: ignore[assignment]
    expect(page.card_by_code(world.state.extra["voucher_code"])).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@then('no voucher card offers a "Lưu mã" button')
def no_save_button(world: World) -> None:
    page: VouchersPage = world.get_page(PageName.VOUCHERS)  # type: ignore[assignment]
    expect(page.voucher_cards.first).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.save_voucher_buttons).to_have_count(0)
    assert world.page.get_by_text("Đã lưu", exact=True).count() == 0


# ── tracking (unchanged behaviour) ───────────────────────────────────────
