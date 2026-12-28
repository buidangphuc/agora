"""Steps for the hand-off code scenarios (change identity-sso-handoff).

API steps drive the gateway; handler steps drive the buyer and seller Next apps over plain HTTP
(no redirect following) so headers, cookies and Location are asserted exactly; browser steps drive
the real pages. Persisted state is read back from identity_db (read only) and QueryAuditLog.
"""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from config.settings import get_settings
from src.api.services import new_shop_name, open_shop
from src.constants import legal_versions as legal
from src.core.base_page import wait_streamed
from tests.e2e.flows.auth_flow import SELLER_SESSION_COOKIE, host_cookie
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

SETTINGS = get_settings()
CONFIRM_TEXT = "Tiếp tục với tài khoản"


def X(world: World) -> dict:
    return world.state.extra


def user(world: World) -> dict:
    return X(world)["u"]


def _new_session_owner(
    world: World, role: str, username: str | None = None, shop: bool = True
) -> dict:
    if username is None:
        owner = ue.register_user(role, "ho", shop=shop)
    else:
        password = SETTINGS.seed_password
        resp = ue.call(
            ue.REGISTER,
            {"phone": username, "password": password, "role": role, **legal.versions()},
        )
        owner = {"username": username, "password": password, "role": role}
        if resp.status_code != 200:
            assert (
                ue.login_raw(username, password).status_code == 200
            ), f"cannot sign in {username[:20]}"
        owner.update(ue.login(owner))
        if shop and role == "seller":
            open_shop(owner["token"], new_shop_name())
    obs = ue.login(owner)
    x = X(world)
    x["u"] = owner
    x["obs"] = obs["token"]
    x["baseline"] = ue.active_session_count(obs["token"])
    return owner


# ── users and codes ──────────────────────────────────────────────────────────


def _settle(page) -> None:
    page.wait_for_load_state("load")
    wait_streamed(page)


@given("a signed-in buyer who is a seller on the buyer app")
@when("a signed-in buyer who is a seller on the buyer app")
@then("a signed-in buyer who is a seller on the buyer app")
def seller_on_buyer_app(world: World) -> None:
    owner = _new_session_owner(world, "seller")
    world.context.add_cookies(
        [{"name": "session", "value": owner["token"], "url": SETTINGS.base_url}]
    )
    X(world)["buyer_session_cookie"] = owner["token"]


# ── browser ──────────────────────────────────────────────────────────────────
def _confirm_button(world: World):  # noqa: ANN202
    return world.page.locator("form button, form input[type=submit]").first


def _login_form(page):  # noqa: ANN001, ANN202
    return page.locator("input[type=password]").first


def _seller_cookies(world: World) -> dict[str, str]:
    return {c["name"]: c["value"] for c in world.context.cookies(SETTINGS.seller_base_url)}


@given("the buyer clicks the seller channel link")
@when("the buyer clicks the seller channel link")
@then("the buyer clicks the seller channel link")
def click_seller_channel(world: World) -> None:
    page = world.page
    if SETTINGS.base_url not in page.url:
        page.goto(f"{SETTINGS.base_url}/")
        _settle(page)
    target = page.get_by_text(re.compile("Kênh Người Bán", re.I)).first
    expect(target).to_be_visible(timeout=15_000)
    target.click()
    page.wait_for_url(re.compile(re.escape(SETTINGS.seller_base_url)), timeout=20_000)


@given("the browser reaches the seller app confirmation page")
@when("the browser reaches the seller app confirmation page")
@then("the browser reaches the seller app confirmation page")
def seller_confirmation(world: World) -> None:
    expect(world.page.get_by_text(re.compile(CONFIRM_TEXT))).to_be_visible(timeout=15_000)
    assert "/auth/handoff" in world.page.url


@given("the buyer clicks the confirmation button")
@when("the buyer clicks the confirmation button")
@then("the buyer clicks the confirmation button")
def click_confirm(world: World) -> None:
    _confirm_button(world).click()
    _settle(world.page)


@given("the browser ends on a seller app page without a login form")
@when("the browser ends on a seller app page without a login form")
@then("the browser ends on a seller app page without a login form")
def ends_on_seller(world: World) -> None:
    page = world.page
    page.wait_for_url(
        lambda url: url.startswith(SETTINGS.seller_base_url) and "/auth/handoff" not in url,
        timeout=20_000,
    )
    assert "/login" not in page.url, page.url
    expect(_login_form(page)).to_have_count(0)


@given("the seller_session cookie is set and the URL holds no code")
@when("the seller_session cookie is set and the URL holds no code")
@then("the seller_session cookie is set and the URL holds no code")
def seller_cookie_set(world: World) -> None:
    assert _seller_cookies(world).get(host_cookie(SETTINGS.seller_base_url, SELLER_SESSION_COOKIE))
    assert "code=" not in world.page.url
