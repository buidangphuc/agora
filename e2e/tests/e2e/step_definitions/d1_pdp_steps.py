"""Steps for frontend/product_detail_ui.feature (ui-phase-product-detail).

Scenario names echo the spec scenarios of openspec/changes/ui-phase-product-detail. Sellers,
listings, variants, images (object-store keys served as PNG through an intercepted route), reviews
and shop names are seeded through the gateway; the buyer's session cookie is injected.
"""

from __future__ import annotations

import base64
import uuid

import httpx
from playwright.sync_api import Locator, expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.api.services import AuthService, ListingService
from src.constants import PageName, timeouts
from src.core.base_page import goto_streamed
from src.models import Listing, User
from src.pages import ListingDetailPage
from src.utils import data as fake
from tests.e2e.flows import login_via_api
from tests.e2e.step_definitions.follow_seller_steps import _principal_id
from tests.e2e.step_definitions.pdp_streaming_steps import _record_beacons
from tests.e2e.support import review_order_support as ros
from tests.e2e.support.plan_support import set_seller_plan
from tests.e2e.support.world import World

SETTINGS = get_settings()
BASE = SETTINGS.base_url.rstrip("/")
_PNG = base64.b64decode(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="
)
_VARIANTS = [
    {"name": "128GB", "sku": "SKU-A", "price": 100_000, "stock": 10},
    {"name": "256GB", "sku": "SKU-B", "price": 150_000, "stock": 3},
    {"name": "512GB", "sku": "SKU-C", "price": 200_000, "stock": 0},
]


# ── helpers ──────────────────────────────────────────────────────────────
def _detail(world: World) -> ListingDetailPage:
    return world.get_page(PageName.LISTING_DETAIL)  # type: ignore[return-value]


def _x(world: World) -> dict:
    return world.state.extra


def _listing_id(world: World) -> str:
    return _x(world)["pdp_listing_id"]


def _seed(
    world: World,
    *,
    title: str | None = None,
    price: int = 100_000,
    stock: int = 12,
    variants: list[dict] | None = None,
    images: int = 0,
    shop_name: str | None = None,
) -> str:
    username = fake.unique_username("pdp_seller")
    token = AuthService().register(username, SETTINGS.seed_password, "seller")
    svc = ListingService(token=token)
    if shop_name:
        svc.upsert_storefront(f"e2e-shop-{uuid.uuid4().hex[:8]}", shop_name)
    listing = Listing(
        title=title or f"[E2E][PDP] {fake.price_vnd():d}",
        category_id="cat-electronics",
        price=price,
        stock=stock,
        status="published",
        description="Mô tả sản phẩm seed cho PDP E2E.",
    )
    listing_id = svc.create_listing(listing, variants=variants)
    if images:
        current = svc.get_listing(listing_id)
        current["imageKeys"] = [f"e2e/pdp/{uuid.uuid4().hex[:6]}-{i}.png" for i in range(images)]
        svc.post("/platform.listing.v1.ListingService/UpdateListing", {"listing": current})
        world.page.route(
            "**/listing-images/**",
            lambda route: route.fulfill(status=200, content_type="image/png", body=_PNG),
        )
        world.add_cleanup(lambda: world.page.unroute_all(behavior="ignoreErrors"))
    stored = svc.get_listing(listing_id)
    _x(world).update(
        pdp_listing_id=listing_id,
        pdp_seller_token=token,
        pdp_seller_id=_principal_id(token),
        pdp_variant_ids={v["name"]: v["id"] for v in stored.get("variants", [])},
        pdp_title=listing.title,
    )
    listing.listing_id = listing_id
    world.state.listing = listing
    return listing_id


def _toast(world: World, text: str | None = None) -> Locator:
    toasts = world.page.get_by_role("status")
    return toasts.filter(has_text=text) if text else toasts


def _sign_in(world: World) -> None:
    login_via_api(world, User(fake.unique_username("pdp_buyer"), SETTINGS.seed_password, "buyer"))


def _open(
    world: World,
    *,
    width: int | None = None,
    record: bool = False,
    query: str = "",
) -> None:
    if width:
        world.page.set_viewport_size({"width": width, "height": 812 if width < 768 else 900})
    if record:
        _record_beacons(world)
    goto_streamed(world.page, f"{BASE}/listing/{_listing_id(world)}{query}")
    expect(_detail(world).add_to_cart_button.first).to_be_visible(timeout=timeouts.NAVIGATION)


# ── Givens ───────────────────────────────────────────────────────────────
@given(parsers.parse("a published listing with stock {stock:d} and a buyer on its page at 1280px"))
def listing_stock_desktop(world: World, stock: int) -> None:
    _seed(world, stock=stock)
    _sign_in(world)
    _open(world, width=1280)


@given("a published listing with variants and a buyer on its page at 375px")
def listing_variants_phone(world: World) -> None:
    _seed(world, variants=_VARIANTS)
    _sign_in(world)
    _open(world, width=375)


def _seed_verified_review(world: World, rating: int, comment: str) -> None:
    """A review by a fresh buyer through that buyer's own completed order (shared fixture).

    Asserts the review author is the buyer who owns the order, so no seeding step relies on a
    foreign order being accepted.
    """
    token = AuthService().register(fake.unique_username("pdp_rev"), SETTINGS.seed_password, "buyer")
    author = User("pdp-rev", SETTINGS.seed_password, "buyer", token=token)
    seller = User(
        "pdp-seller", SETTINGS.seed_password, "seller", token=_x(world)["pdp_seller_token"]
    )
    review = ros.seed_verified_review(world, author, seller, _listing_id(world), rating, comment)
    assert review.get("verifiedPurchase") is True, f"seeded review is not verified: {review}"
    assert review.get("userId") == _principal_id(
        token
    ), f"review author {review.get('userId')} is not the order owner {_principal_id(token)}"


# ── Variants and purchase ────────────────────────────────────────────────


@when("the buyer scrolls to the bottom of the page")
def scroll_bottom(world: World) -> None:
    world.page.evaluate("() => window.scrollTo(0, document.documentElement.scrollHeight)")
    world.page.wait_for_timeout(400)


@then("the last element of the page is fully visible above the buy bar")
def last_element_clear(world: World) -> None:
    bar = _detail(world).buy_bar.bounding_box()
    assert bar, "buy bar not rendered"
    last = world.page.evaluate("""() => {
          const els = [...document.querySelectorAll('body *')].filter((e) => {
            const r = e.getBoundingClientRect(); return r.height > 0 && r.width > 0
              && getComputedStyle(e).position !== 'fixed' && !e.closest('[data-testid=buy-bar]'); });
          const bottomMost = els.reduce((a, b) =>
            (a.getBoundingClientRect().bottom >= b.getBoundingClientRect().bottom ? a : b));
          const r = bottomMost.getBoundingClientRect();
          return {bottom: r.bottom, tag: bottomMost.tagName};
        }""")
    assert last["bottom"] <= bar["y"] + 1, f"content ({last}) is covered by the buy bar at {bar}"


# ── Q&A ──────────────────────────────────────────────────────────────────
class LoginPageWait:
    @staticmethod
    def wait(world: World, locator: Locator) -> None:
        from src.pages import LoginPage

        LoginPage(world.page).wait_until_interactive(locator)


@when("the buyer types a question and submits")
def ask_question(world: World) -> None:
    form = world.page.get_by_test_id("qa-ask-form")
    area = form.get_by_label("Câu hỏi của bạn")
    LoginPageWait.wait(world, area)
    _x(world)["question"] = f"Sản phẩm này bảo hành bao lâu? {uuid.uuid4().hex[:6]}"
    area.fill(_x(world)["question"])
    _x(world)["ask_button"] = form.get_by_role("button", name="Đặt câu hỏi")
    _x(world)["ask_button"].click()


@then(
    "the submit button is pending, then a success toast appears, the textarea clears and the "
    "question is listed"
)
def question_asked(world: World) -> None:
    button = _x(world)["ask_button"]
    expect(button).to_have_attribute("aria-busy", "true", timeout=timeouts.SHORT)
    expect(_toast(world).first).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(world.page.get_by_test_id("qa-ask-form").get_by_label("Câu hỏi của bạn")).to_have_value(
        ""
    )
    expect(
        world.page.get_by_test_id("qa-item").filter(has_text=_x(world)["question"])
    ).to_have_count(1, timeout=timeouts.NAVIGATION)


# ── Not found, loading, similar items ────────────────────────────────────
@when(parsers.parse('the visitor requests the unknown listing "{listing_id}"'))
def request_unknown(world: World, listing_id: str) -> None:
    _x(world)["last_response"] = world.page.goto(
        f"{BASE}/listing/{listing_id}", wait_until="domcontentloaded"
    )


@then(
    parsers.parse('the response status is 404 and the Result offers "{primary}" and "{secondary}"')
)
def not_found_result(world: World, primary: str, secondary: str) -> None:
    assert _x(world)["last_response"].status == 404
    expect(world.page.get_by_role("heading", name="Không tìm thấy sản phẩm")).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
    expect(world.page.get_by_role("link", name=primary)).to_have_attribute("href", "/")
    expect(world.page.get_by_role("link", name=secondary)).to_have_attribute("href", "/search")


@when("the buyer loads the listing over a throttled network")
def load_throttled(world: World) -> None:
    cdp = world.context.new_cdp_session(world.page)
    cdp.send("Network.enable")
    cdp.send(
        "Network.emulateNetworkConditions",
        {
            "offline": False,
            "latency": 300,
            "downloadThroughput": 200_000,
            "uploadThroughput": 100_000,
        },
    )
    cdp.send("Emulation.setCPUThrottlingRate", {"rate": 4})
    # Shifts are attributed to the page content (<main>); the global disclaimer banner above it
    # re-wraps once its web font loads, which is outside this route and recorded separately.
    world.page.add_init_script("""window.__cls = 0; window.__shifts = [];
        new PerformanceObserver((l) => { for (const e of l.getEntries()) {
          if (e.hadRecentInput) continue;
          const inMain = e.sources.some((s) => { const n = s.node && (s.node.nodeType === 3
            ? s.node.parentElement : s.node); return n && n.closest && n.closest('main'); });
          window.__shifts.push({value: e.value, inMain, sources: e.sources.map((s) =>
            (s.node ? s.node.nodeName + ' ' + (s.node.textContent || '').slice(0, 30) : '?') +
            ' y ' + Math.round(s.previousRect.y) + '->' + Math.round(s.currentRect.y))});
          if (inMain) window.__cls += e.value; } })
          .observe({type: 'layout-shift', buffered: true});""")
    world.page.goto(f"{BASE}/listing/{_listing_id(world)}", wait_until="load")
    expect(_detail(world).add_to_cart_button.first).to_be_visible(timeout=timeouts.NAVIGATION)
    world.page.wait_for_timeout(3000)


@then("the measured layout shift of the page is 0")
def cls_zero(world: World) -> None:
    cls = world.page.evaluate("() => window.__cls")
    shifts = world.page.evaluate("() => window.__shifts")
    assert cls == 0, f"cumulative layout shift is {cls}, expected 0: {shifts}"


@given("one seller's published listings with descriptions of 1 to 40 characters")
def listings_description_sweep(world: World) -> None:
    token = AuthService().register(
        fake.unique_username("pdp_sweep"), SETTINGS.seed_password, "seller"
    )
    set_seller_plan(token)
    svc = ListingService(token=token)
    _x(world)["pdp_sweep"] = {
        length: svc.create_listing(
            Listing(
                title="[E2E][PDP] stream sweep",
                category_id="cat-electronics",
                price=100_000,
                stock=3,
                status="published",
                description="x" * length,
            )
        )
        for length in range(1, 41)
    }


@when("a visitor requests the product page of each of them")
def request_sweep_pages(world: World) -> None:
    results: dict[int, str] = {}
    with httpx.Client(timeout=30.0) as client:
        for length, listing_id in _x(world)["pdp_sweep"].items():
            try:
                resp = client.get(f"{BASE}/listing/{listing_id}")
                results[length] = (
                    resp.text if resp.status_code == 200 else f"status {resp.status_code}"
                )
            except httpx.HTTPError as exc:
                results[length] = f"stream cut: {type(exc).__name__}"
    _x(world)["pdp_sweep_html"] = results


@then("every response completes with the whole document, including the Q&A section")
def sweep_pages_complete(world: World) -> None:
    broken = {
        length: (
            body if body.startswith(("status ", "stream cut")) else f"{len(body)} bytes, incomplete"
        )
        for length, body in _x(world)["pdp_sweep_html"].items()
        if not (body.rstrip().endswith("</html>") and 'id="qa"' in body)
    }
    assert not broken, broken
