from __future__ import annotations

import re

from playwright.sync_api import Page, expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from tests.e2e.flows.auth_flow import session_cookies, sign_in_admin_app
from tests.e2e.support import dde_support as d
from tests.e2e.support import dispute_cases_ui_support as ui
from tests.e2e.support import odr_support as odr
from tests.e2e.support import prm_rma_support as r
from tests.e2e.support.oic_order_support import OicWorld
from tests.e2e.support.world import World

RETURNS_TAB = "Trả hàng / Hoàn tiền"
ACCEPTED_BADGE = re.compile("Đã chấp nhận hoàn|Đang chuyển tiền|Tiền đã về")
CONFIRM_TEXT = (
    "Xác nhận người mua thắng và được nhận 200.000đ? Đơn trả trực tuyến sẽ được hoàn tiền. "
    "Với đơn tiền mặt, người bán phải trả người mua và ví của người bán bị giữ đến khi người mua "
    "xác nhận. Đây là toàn bộ khoản có thể hoàn; số cuối cùng được tính lại khi áp dụng phán quyết."
)


def world_of(world: World) -> OicWorld:
    return world.state.extra.setdefault("dcu", OicWorld())


def base(world: World) -> str:
    return world.settings.base_url.rstrip("/")


def admin_base(world: World) -> str:
    return world.settings.admin_base_url.rstrip("/")


def host_for(world: World, path: str) -> str:
    return admin_base(world) if path.startswith("/admin") else base(world)


def sign_in(world: World, token: str) -> None:
    world.context.add_cookies(session_cookies(world.settings, token))
    sign_in_admin_app(world, token)


def goto(world: World, path: str) -> None:
    world.page.goto(f"{host_for(world, path)}{path}", wait_until="domcontentloaded")


def dispute_path(w: OicWorld) -> str:
    return f"/admin/disputes?dispute={w.data['dispute_id']}"


def open_returns_tab(page: Page) -> None:
    page.get_by_role("tab", name=RETURNS_TAB).click()


def open_order_as_buyer(world: World) -> None:
    w = world_of(world)
    sign_in(world, w.actors["buyer"].token)
    goto(world, f"/account/orders/{w.orders['order']}")
    open_returns_tab(world.page)


def detail_card(page: Page):
    return page.get_by_role("main").get_by_role("listitem").filter(has_text="Trạng thái: ").first


def choose_ruling(page: Page, label: str) -> None:
    radio = page.get_by_role("radio", name=label)
    if radio.count():
        radio.first.check()
        return
    page.get_by_label("Phán quyết").select_option(label=label)


@given("an OPEN dispute on that rejected return")
def seeded_open(world: World) -> None:
    ui.seed(world_of(world), "open")


@given("the dispute admin is signed in the browser")
def admin_signed_in(world: World) -> None:
    sign_in(world, d.admin(world_of(world)).token)


@when("the dispute buyer is signed in the browser")
def buyer_signed_in(world: World) -> None:
    sign_in(world, world_of(world).actors["buyer"].token)


@when("the admin opens the dispute detail by deep link")
def admin_deep_link(world: World) -> None:
    goto(world, dispute_path(world_of(world)))


@then(parsers.parse('the dispute detail shows "{text}"'))
def detail_shows(world: World, text: str) -> None:
    expect(detail_card(world.page).get_by_text(text).first).to_be_visible(timeout=timeouts.DEFAULT)


@when(parsers.parse('the admin clicks "{name}" on the dispute detail'))
def admin_clicks(world: World, name: str) -> None:
    scope = world.page.get_by_role("dialog") if name == "Xác nhận" else detail_card(world.page)
    scope.get_by_role("button", name=name, exact=True).click()


@then(parsers.parse('the dispute detail offers "{name}"'))
def detail_offers(world: World, name: str) -> None:
    expect(detail_card(world.page).get_by_role("button", name=name, exact=True)).to_be_visible(
        timeout=timeouts.DEFAULT
    )


@then(parsers.parse('the browser is on the dispute detail at "{query}"'))
def on_detail(world: World, query: str) -> None:
    w = world_of(world)
    expect(world.page).to_have_url(
        f"{admin_base(world)}/admin/disputes?{query.replace('<id>', w.data['dispute_id'])}",
        timeout=timeouts.DEFAULT,
    )


@when(parsers.parse('the admin picks the ruling "{label}"'))
def admin_picks_ruling(world: World, label: str) -> None:
    choose_ruling(world.page, label)


@then("the dispute detail shows the buyer-favour confirmation")
def shows_confirmation(world: World) -> None:
    expect(world.page.get_by_text(CONFIRM_TEXT)).to_be_visible(timeout=timeouts.DEFAULT)


@when("the buyer reloads the order after the refund settles")
def buyer_reloads_after_refund(world: World) -> None:
    w = world_of(world)
    odr.wait_return_state(w, r.REFUND_DECIDED, 60)
    open_order_as_buyer(world)


@then("the returns tab shows the refund of the return as accepted")
def return_text(world: World) -> None:
    badge = world.page.get_by_test_id("undo-badge").filter(visible=True)
    expect(badge.first).to_have_text(ACCEPTED_BADGE, timeout=timeouts.DEFAULT)


@then(parsers.parse('the order detail dispute shows the ruling "{ruling}"'))
def dispute_ruling(world: World, ruling: str) -> None:
    expect(world.page.get_by_text(ruling).first).to_be_visible(timeout=timeouts.DEFAULT)
