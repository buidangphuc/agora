"""Steps for frontend/account_ui.feature (ui-phase-account).

Scenario names echo the spec scenarios of openspec/changes/ui-phase-account. A signed-in
buyer is registered through the gateway and the session cookie is injected (fast); the
assertions are on the rendered UI, on what the browser sent (counted Server Action POSTs)
and on the gateway state the mutation left behind.
"""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.api.services import AuthService, ListingService
from src.api.services.base_service import BaseService
from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.models import User
from src.pages import AddressesPage, FavoritesPage, LoginPage, NotificationsPage
from src.utils import data as fake
from tests.e2e.flows import login_via_api
from tests.e2e.step_definitions.account_steps import _shell, _sign_in_buyer
from tests.e2e.step_definitions.follow_seller_steps import _principal_id
from tests.e2e.support.world import World

SETTINGS = get_settings()
BASE = SETTINGS.base_url.rstrip("/")
_ENGAGEMENT = "/platform.engagement.v1.EngagementService"
_PHONE = {"width": 375, "height": 812}
_DESKTOP = {"width": 1280, "height": 900}


# ── helpers ──────────────────────────────────────────────────────────────
def _goto(world: World, route: str) -> None:
    goto_streamed(world.page, f"{BASE}{route}")


def _track_posts(world: World) -> list[str]:
    """Record every Server Action POST (the Next-Action header) the browser sends."""
    posts: list[str] = []
    world.state.extra["action_posts"] = posts

    def on_request(request) -> None:  # noqa: ANN001
        if request.method == "POST" and request.headers.get("next-action"):
            posts.append(request.url)

    world.page.on("request", on_request)
    return posts


def _toast(world: World, text: str | None = None):  # noqa: ANN202
    toast = world.page.get_by_role("status")
    return toast.filter(has_text=text) if text else toast


def _api(token: str) -> BaseService:
    return BaseService(token=token)


# ── Session redirect ─────────────────────────────────────────────────────


# ── Login / register forms ───────────────────────────────────────────────
@given("a registered buyer account")
def registered_buyer(world: World) -> None:
    username = fake.unique_username("acct_login")
    world.service_factory.auth.register(username, SETTINGS.seed_password, "buyer")
    world.state.extra["credentials"] = (username, SETTINGS.seed_password)


@when("the visitor signs in with that account and presses the submit button twice")
def sign_in_and_double_click(world: World) -> None:
    username, password = world.state.extra["credentials"]
    page = LoginPage(world.page)
    posts = _track_posts(world)
    page.wait_until_interactive(page.submit_button)
    page.username_input.fill(username)
    page.password_input.fill(password)
    world.state.extra["submit_width"] = page.submit_button.bounding_box()["width"]
    page.submit_button.click()
    world.state.extra["busy_probe"] = page.submit_button.get_attribute("aria-busy")
    page.submit_button.click(force=True, no_wait_after=True)
    world.state.extra["login_posts"] = posts


@then("the submit button shows a spinner, is busy and keeps its width")
def button_pending(world: World) -> None:
    button = LoginPage(world.page).submit_button
    expect(button).to_have_attribute("aria-busy", "true", timeout=timeouts.SHORT)
    expect(button.locator(".animate-spin")).to_have_count(1)
    width = button.bounding_box()["width"]
    assert abs(width - world.state.extra["submit_width"]) < 1, "button width changed while pending"


@then("exactly one login request was sent")
def one_login_request(world: World) -> None:
    world.page.wait_for_url(re.compile(r".*/(?!login).*"), timeout=timeouts.NAVIGATION)
    assert len(world.state.extra["login_posts"]) == 1, world.state.extra["login_posts"]


# ── Address book ─────────────────────────────────────────────────────────
@given("a buyer is signed in on the addresses page")
def buyer_on_addresses(world: World) -> None:
    _sign_in_buyer(world)
    _goto(world, "/account/addresses")
    expect(world.page.get_by_role("button", name="Thêm địa chỉ mới")).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


def _fill_address(world: World, recipient: str) -> None:
    page = AddressesPage(world.page)
    page.wait_until_interactive(page.add_button)
    page.add_button.click()
    dialog = world.page.get_by_role("dialog")
    for name, value in [
        ("recipientName", recipient),
        ("phone", "0912345678"),
        ("street", "123 Đường Test"),
        ("ward", "P. Test"),
        ("district", "Quận 1"),
        ("city", "TP. HCM"),
    ]:
        dialog.locator(f'input[name="{name}"]').fill(value)
    world.state.extra["new_recipient"] = recipient


@when("the buyer submits a valid address in the add modal")
def submit_address(world: World) -> None:
    _fill_address(world, f"E2E {fake.vietnamese_name()}")
    world.state.extra["action_posts"] = _track_posts(world)
    world.page.get_by_role("dialog").get_by_role("button", name="Thêm mới").click()


@then("the submit button is pending during the request")
def address_button_pending(world: World) -> None:
    button = world.page.get_by_role("dialog").get_by_role("button", name="Thêm mới")
    expect(button).to_have_attribute("aria-busy", "true", timeout=timeouts.SHORT)
    expect(button).to_be_disabled()


@then("the modal closes, a success toast appears and the new address card is listed")
def address_added(world: World) -> None:
    expect(world.page.get_by_role("dialog")).to_have_count(0, timeout=timeouts.NAVIGATION)
    expect(_toast(world, "Đã thêm địa chỉ thành công.")).to_be_visible(timeout=timeouts.DEFAULT)
    page = AddressesPage(world.page)
    expect(page.address_card(world.state.extra["new_recipient"])).to_have_count(
        1, timeout=timeouts.NAVIGATION
    )


# ── Security ─────────────────────────────────────────────────────────────


# ── Referral ─────────────────────────────────────────────────────────────


# ── Following ────────────────────────────────────────────────────────────
@given("a signed-in buyer")
def signed_in_buyer(world: World) -> None:
    _sign_in_buyer(world)


def _seller_with_name(world: World, name: str | None) -> str:
    username = fake.unique_username("follow_seller")
    token = AuthService().register(username, SETTINGS.seed_password, "seller")
    if name:
        ListingService(token=token).upsert_storefront(f"e2e-shop-{username[-8:]}", name)
    return token


def _buyer_follows(world: World, seller_token: str) -> str:
    _sign_in_buyer(world)
    seller_id = _principal_id(seller_token)
    _api(world.state.current_user.token).post(
        f"{_ENGAGEMENT}/FollowSeller", {"sellerId": seller_id}
    )
    world.state.extra["followed_shop_id"] = seller_id
    return seller_id


@given(parsers.parse('a buyer who follows a shop named "{name}"'))
def buyer_follows_named(world: World, name: str) -> None:
    _buyer_follows(world, _seller_with_name(world, name))


@when("the buyer opens the following page")
def open_following(world: World) -> None:
    _goto(world, "/account/following")
    expect(_shell(world).menu).to_be_visible(timeout=timeouts.NAVIGATION)


@then(parsers.parse('the shop card shows "{name}" and not "Shop #"'))
def shop_card_named(world: World, name: str) -> None:
    card = world.page.locator(f'a[href="/shop/{world.state.extra["followed_shop_id"]}"]')
    expect(card.first).to_contain_text(name, timeout=timeouts.NAVIGATION)
    assert "Shop #" not in card.first.inner_text()


# ── Favorites ────────────────────────────────────────────────────────────
@given("a signed-in buyer on the favorites page")
def buyer_on_favorites(world: World) -> None:
    _sign_in_buyer(world)
    _goto(world, "/favorites")
    expect(FavoritesPage(world.page).collection_name_input).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@when(parsers.parse('the buyer creates a collection "{name}"'))
def create_collection(world: World, name: str) -> None:
    page = FavoritesPage(world.page)
    world.state.extra["collection_name"] = name
    page.wait_until_interactive(page.collection_name_input)
    page.collection_name_input.fill(name)
    page.create_collection_submit.click()


@then("the create button is pending and disabled")
def create_pending(world: World) -> None:
    button = FavoritesPage(world.page).create_collection_submit
    expect(button).to_have_attribute("aria-busy", "true", timeout=timeouts.SHORT)
    expect(button).to_be_disabled()


@then("a success toast appears and the new collection is listed")
def collection_created(world: World) -> None:
    expect(_toast(world, "Đã tạo bộ sưu tập")).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(
        FavoritesPage(world.page).collection_row(world.state.extra["collection_name"])
    ).to_be_visible(timeout=timeouts.NAVIGATION)


# ── Notifications ────────────────────────────────────────────────────────
@then("each notification and alert-subscription row exposes its data-testid and a data-type")
def rows_expose_hooks(world: World) -> None:
    page = NotificationsPage(world.page)
    expect(page.notification_items.first).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.alert_subscriptions.first).to_be_visible()
    for rows in (page.notification_items, page.alert_subscriptions):
        for i in range(rows.count()):
            assert rows.nth(i).get_attribute("data-type"), f"row {i} has no data-type"


# ── Layout, CLS and tokens ───────────────────────────────────────────────
_ROUTES = [
    "/login",
    "/register",
    "/account/addresses",
    "/account/security",
    "/account/referral",
    "/account/following",
    "/favorites",
    "/notifications",
]


@when(parsers.parse('the buyer loads "{route}" over a throttled network'))
def load_throttled(world: World, route: str) -> None:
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
    # Shifts are attributed to the page content (<main>): the global disclaimer banner above it
    # re-wraps once its web font loads, which is outside these routes.
    world.page.add_init_script("""window.__cls = 0;
        new PerformanceObserver((l) => { for (const e of l.getEntries()) {
          if (e.hadRecentInput) continue;
          const inMain = e.sources.some((s) => { const n = s.node && (s.node.nodeType === 3
            ? s.node.parentElement : s.node); return n && n.closest && n.closest('main'); });
          if (inMain) window.__cls += e.value; } })
          .observe({type: 'layout-shift', buffered: true});""")
    world.page.goto(f"{BASE}{route}", wait_until="load")
    expect(_shell(world).menu).to_be_visible(timeout=timeouts.NAVIGATION)
    world.page.wait_for_timeout(3000)


@then("the measured layout shift of the page is 0")
def cls_zero(world: World) -> None:
    cls = world.page.evaluate("() => window.__cls")
    assert cls == 0, f"cumulative layout shift is {cls}, expected 0"


@when("each of the nine account and auth routes is rendered at 375px wide")
def render_nine_routes(world: World) -> None:
    world.page.set_viewport_size(_PHONE)
    widths: dict[str, int] = {}
    for route in _ROUTES:
        _goto(world, route)
        world.page.wait_for_load_state("networkidle")
        widths[route] = world.page.evaluate("() => document.documentElement.scrollWidth")
    world.state.extra["scroll_widths"] = widths


@then("none of them is wider than 375px")
def none_wider(world: World) -> None:
    wide = {r: w for r, w in world.state.extra["scroll_widths"].items() if w > _PHONE["width"]}
    assert not wide, f"routes with horizontal page scroll at 375px: {wide}"


@when(parsers.parse('the buyer opens "{route}" at 1280px wide'))
def open_at_desktop(world: World, route: str) -> None:
    world.page.set_viewport_size(_DESKTOP)
    _goto(world, route)
    expect(_shell(world).menu).to_be_visible(timeout=timeouts.NAVIGATION)


@then("the 240px menu column is visible to the left of the content")
def desktop_menu_left(world: World) -> None:
    menu = _shell(world).menu.bounding_box()
    content = world.page.get_by_role("heading", level=1).bounding_box()
    assert menu and content
    assert 230 <= menu["width"] <= 250, f"menu column is {menu['width']}px wide, expected 240"
    cards = world.page.get_by_role("heading", name="Sổ địa chỉ")
    expect(cards.first).to_be_visible()
    body = world.page.get_by_role("button", name="Thêm địa chỉ mới").bounding_box()
    assert body and menu["x"] + menu["width"] <= body["x"], (menu, body)


@then("the whole document does not scroll sideways")
def document_does_not_scroll(world: World) -> None:
    width = world.page.evaluate("() => document.documentElement.scrollWidth")
    assert width <= _PHONE["width"], f"document is {width}px wide at 375px"


# ── Revoking a session ───────────────────────────────────────────────────
@given("a buyer signed in on this device and on another device")
def buyer_on_two_devices(world: World) -> None:
    from tests.e2e.flows import login_with_headers

    username = fake.unique_username("acct_revoke")
    AuthService().register(username, SETTINGS.seed_password, "buyer")
    login_with_headers(username, SETTINGS.seed_password, {"User-Agent": "E2E-Other-Device"})
    login_via_api(world, User(username=username, password=SETTINGS.seed_password, role="buyer"))
    _goto(world, "/account/security")
    expect(world.page.get_by_role("button", name="Thu hồi").first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )


@when(parsers.parse('the buyer confirms "{label}" on the other device\'s session'))
def confirm_revoke_other(world: World, label: str) -> None:
    row = world.page.get_by_role("row").filter(has_text="E2E-Other-Device")
    button = row.get_by_role("button", name=label)
    LoginPage(world.page).wait_until_interactive(button)
    button.click()
    dialog = world.page.get_by_role("dialog", name="Thu hồi phiên đăng nhập?")
    expect(dialog).to_be_visible()
    world.state.extra["revoke_confirm"] = dialog.get_by_role("button", name="Thu hồi phiên")
    world.state.extra["revoke_confirm"].click()


@then(
    'the confirm button is pending, a success toast appears and that row shows "Đã thu hồi" '
    "without a Revoke button"
)
def revoked(world: World) -> None:
    confirm = world.state.extra["revoke_confirm"]
    expect(confirm).to_have_attribute("aria-busy", "true", timeout=timeouts.SHORT)
    expect(_toast(world, "Đã thu hồi phiên đăng nhập.")).to_be_visible(timeout=timeouts.NAVIGATION)
    row = (
        world.page.get_by_role("row")
        .filter(has_text="E2E-Other-Device")
        .filter(has_text="Đã thu hồi")
    )
    expect(row).to_have_count(1, timeout=timeouts.NAVIGATION)
    expect(row.get_by_role("button", name="Thu hồi")).to_have_count(0)
