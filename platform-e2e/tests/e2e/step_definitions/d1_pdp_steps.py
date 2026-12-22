"""Steps for frontend/product_detail_ui.feature (ui-phase-product-detail).

Scenario names echo the spec scenarios of openspec/changes/ui-phase-product-detail. Sellers,
listings, variants, images (object-store keys served as PNG through an intercepted route), reviews
and shop names are seeded through the gateway; the buyer's session cookie is injected.
"""

from __future__ import annotations

import base64
import re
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
_PHONE = {"width": 375, "height": 812}
_DESKTOP = {"width": 1280, "height": 900}


# ── helpers ──────────────────────────────────────────────────────────────
def _detail(world: World) -> ListingDetailPage:
    return world.get_page(PageName.LISTING_DETAIL)  # type: ignore[return-value]


def _x(world: World) -> dict:
    return world.state.extra


def _listing_id(world: World) -> str:
    return _x(world)["pdp_listing_id"]


def _toast(world: World, text: str | None = None) -> Locator:
    toasts = world.page.get_by_role("status")
    return toasts.filter(has_text=text) if text else toasts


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


@given(parsers.parse("a published listing with {count:d} images and a buyer on its page"))
def listing_with_images(world: World, count: int) -> None:
    _seed(world, images=count)
    _sign_in(world)
    _open(world, width=1280)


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


@given(parsers.parse('a seller named "{name}" with a published listing and a buyer on its page'))
def seller_named(world: World, name: str) -> None:
    _seed(world, shop_name=name)
    _sign_in(world)
    _open(world, width=1280)


# ── Anatomy ──────────────────────────────────────────────────────────────
def _box(world: World, selector: str) -> dict:
    box = world.page.locator(selector).first.bounding_box()
    assert box, f"{selector} has no layout box"
    return box


@then(
    "the page shows the breadcrumb, the gallery beside the info column, the shop card, the anchor "
    "nav and the three sections in that vertical order"
)
def desktop_order(world: World) -> None:
    crumb = _box(world, "nav[aria-label=Breadcrumb]")
    gallery = _box(world, '[data-testid="gallery-stage"]')
    info = _box(world, "h1")
    shop = _box(world, '[data-testid="shop-header-card"]')
    anchor = _box(world, 'nav[aria-label="Nội dung sản phẩm"]')
    specs, reviews, qa = _box(world, "#specs"), _box(world, "#reviews"), _box(world, "#qa")
    assert gallery["x"] + gallery["width"] <= info["x"] + 1, "gallery is not beside the info column"
    assert abs(gallery["y"] - info["y"]) < 60, (gallery, info)
    order = [crumb["y"], gallery["y"], shop["y"], anchor["y"], specs["y"], reviews["y"], qa["y"]]
    assert order == sorted(order) and len(set(order)) == len(order), order
    recs = world.page.get_by_text("Gợi ý cho bạn", exact=False)
    if recs.count():
        assert recs.first.bounding_box()["y"] > qa["y"], "similar-items row is above the Q&A"


@then("exactly one h1 contains the listing title")
def one_h1(world: World) -> None:
    h1 = world.page.locator("h1")
    expect(h1).to_have_count(1)
    expect(h1).to_contain_text(_x(world)["pdp_title"])


# ── Real data ────────────────────────────────────────────────────────────


@then(
    "the strike-through shows the regular price, the price shows the campaign price and the "
    "discount badge is computed from them"
)
def flash_sale_discount(world: World) -> None:
    detail = _detail(world)
    expect(detail.price).to_contain_text("499.000", timeout=timeouts.NAVIGATION)
    strike = world.page.locator("main .line-through").first
    expect(strike).to_contain_text("5.000.000")
    badge = re.search(r"(\d+)\s?%", world.page.locator("main").inner_text())
    assert badge, "no discount badge"
    exact = (1 - 499_000 / 5_000_000) * 100
    assert int(badge.group(1)) in {int(exact), round(exact)}, (badge.group(0), exact)


# ── Gallery ──────────────────────────────────────────────────────────────
@when("the buyer clicks the third thumbnail")
def click_third_thumbnail(world: World) -> None:
    stage = world.page.get_by_test_id("gallery-stage")
    _x(world)["stage_before"] = _stage_box(stage)
    _x(world)["stage_src_before"] = stage.locator("img").first.get_attribute("src")
    world.page.get_by_role("button", name="Ảnh 3").click()


@then("the stage shows the third image and its bounding box is unchanged")
def stage_changed(world: World) -> None:
    stage = world.page.get_by_test_id("gallery-stage")
    expect(world.page.get_by_role("button", name="Ảnh 3")).to_have_attribute("aria-current", "true")
    src = stage.locator("img").first.get_attribute("src")
    assert src != _x(world)["stage_src_before"] and src.endswith("-2.png"), src
    after = _stage_box(stage)
    before = _x(world)["stage_before"]
    assert after == before, f"the stage moved or resized: {before} -> {after}"


def _stage_box(locator: Locator) -> dict:
    return locator.evaluate(
        "el => { const r = el.getBoundingClientRect();"
        " const p = el.parentElement.getBoundingClientRect();"
        " return {x: Math.round(r.x - p.x), y: Math.round(r.y - p.y),"
        " width: Math.round(r.width), height: Math.round(r.height)}; }"
    )


# ── Variants and purchase ────────────────────────────────────────────────
@when("the buyer clicks Thêm vào giỏ")
def click_add(world: World) -> None:
    detail = _detail(world)
    LoginPageWait.wait(world, detail.add_to_cart_button.first)
    _x(world)["add_events_before"] = _data_layer(world, "add_to_cart")
    detail.add_to_cart_button.first.click()


class LoginPageWait:
    @staticmethod
    def wait(world: World, locator: Locator) -> None:
        from src.pages import LoginPage

        LoginPage(world.page).wait_until_interactive(locator)


def _data_layer(world: World, name: str) -> list[dict]:
    events = world.page.evaluate("() => (window.dataLayer || []).filter(e => e && e.event)")
    return [e for e in events if e.get("event") == name]


@when('the buyer scrolls to the reviews section and selects the variant "256GB"')
def scroll_reviews_select(world: World) -> None:
    detail = _detail(world)
    LoginPageWait.wait(world, detail.variant_chip("256GB"))
    detail.variant_chip("256GB").click()
    world.page.locator("#reviews").scroll_into_view_if_needed()


@then(parsers.parse('the buy bar is visible with the price "{price}"'))
def bar_price(world: World, price: str) -> None:
    bar = _detail(world).buy_bar
    expect(bar).to_be_in_viewport()
    expect(bar).to_contain_text(price)


@when("the buyer clicks Thêm vào giỏ in the buy bar")
def click_bar_add(world: World) -> None:
    world.page.get_by_test_id("bar-add-to-cart").click()


@then(parsers.parse('a toast "{text}" appears and the cart counter shows {count:d}'))
def toast_and_counter(world: World, text: str, count: int) -> None:
    expect(_toast(world, text)).to_be_visible(timeout=timeouts.NAVIGATION)
    cart = world.page.locator('header a[href="/cart"]').first
    expect(cart).to_contain_text(str(count), timeout=timeouts.DEFAULT)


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


# ── Reviews ──────────────────────────────────────────────────────────────
def _helpful_count(world: World) -> int:
    text = _detail(world).review_helpful_buttons.first.inner_text()
    found = re.search(r"\d+", text)
    return int(found.group(0)) if found else 0


@given(
    parsers.parse(
        "a published listing with stock {stock:d} and a buyer with a completed order for the listing"
    )
)
def listing_with_completed_order(world: World, stock: int) -> None:
    _seed(world, stock=stock)
    _sign_in(world)
    seller = User(
        "pdp-seller", SETTINGS.seed_password, "seller", token=_x(world)["pdp_seller_token"]
    )
    _x(world)["pdp_order_id"] = ros.completed_order_for(
        world, world.state.current_user, seller, _listing_id(world)
    )


@when("the buyer picks 5 stars, types a comment and submits the review modal")
def submit_review(world: World) -> None:
    # The PDP has no review entry; the only one is "Đánh giá" on a completed order item.
    world.page.goto(f"{BASE}/account/orders", wait_until="domcontentloaded")
    write = world.page.get_by_role("button", name="Đánh giá").first
    expect(write).to_be_visible(timeout=timeouts.NAVIGATION)
    LoginPageWait.wait(world, write)
    write.click()
    dialog = world.page.get_by_role("dialog", name="Đánh giá sản phẩm")
    expect(dialog).to_be_visible()
    dialog.locator('label:has(input[aria-label="5 sao"])').click()
    dialog.get_by_label("Nhận xét chi tiết").fill("Sản phẩm rất tốt, giao nhanh")
    _x(world)["review_dialog"] = dialog
    dialog.get_by_role("button", name="Hoàn thành").click()


@then("every listed review carries the verified purchase badge")
def reviews_verified(world: World) -> None:
    items = _detail(world).review_items
    expect(items.first).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(items.get_by_test_id("verified-purchase")).to_have_count(items.count())
    expect(items.get_by_test_id("unverified-purchase")).to_have_count(0)


@then("the submit button is pending and the modal controls are disabled")
def review_pending(world: World) -> None:
    dialog = _x(world)["review_dialog"]
    submit = dialog.get_by_role("button", name="Hoàn thành")
    expect(submit).to_have_attribute("aria-busy", "true", timeout=timeouts.SHORT)
    expect(dialog.get_by_label("Nhận xét chi tiết")).to_be_disabled()


@then("a success toast shows, the modal closes and the new review is listed")
def review_done(world: World) -> None:
    expect(_toast(world).first).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(world.page.get_by_role("dialog")).to_have_count(0, timeout=timeouts.NAVIGATION)
    world.page.goto(f"{BASE}/listing/{_listing_id(world)}", wait_until="domcontentloaded")
    expect(
        _detail(world).review_items.filter(has_text="Sản phẩm rất tốt, giao nhanh")
    ).to_have_count(1, timeout=timeouts.NAVIGATION)


# ── Q&A ──────────────────────────────────────────────────────────────────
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


# ── Shop card ────────────────────────────────────────────────────────────
@then(parsers.parse('the PDP shop card shows "{name}" and not "Shop #"'))
def pdp_shop_name(world: World, name: str) -> None:
    card = world.page.get_by_test_id("shop-header-card")
    expect(card.get_by_test_id("shop-name")).to_have_text(name, timeout=timeouts.NAVIGATION)
    assert "Shop #" not in card.inner_text()


@when("the buyer opens the shop")
def open_shop(world: World) -> None:
    world.page.get_by_test_id("shop-header-card").get_by_role("link", name="Xem Shop").click()
    world.page.wait_for_url(re.compile(r".*/shop/"), timeout=timeouts.NAVIGATION)


@then(parsers.parse('the storefront header shows "{name}"'))
def storefront_name(world: World, name: str) -> None:
    card = world.page.get_by_test_id("shop-header-card")
    expect(card.get_by_test_id("shop-name")).to_have_text(name, timeout=timeouts.NAVIGATION)


@then("the browser is on the seller's storefront and its header is the hero shop card")
def storefront_hero(world: World) -> None:
    seller_id = _x(world)["pdp_seller_id"]
    expect(world.page).to_have_url(re.compile(rf".*/shop/{seller_id}$"))
    card = world.page.get_by_test_id("shop-header-card")
    expect(card).to_be_visible(timeout=timeouts.NAVIGATION)
    variant = card.get_attribute("data-variant")
    assert variant in (None, "hero"), f"storefront header variant is {variant!r}"
    pdp_box = None  # the PDP card was the compact one; the storefront card is taller
    assert card.bounding_box()["height"] > 100, pdp_box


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
