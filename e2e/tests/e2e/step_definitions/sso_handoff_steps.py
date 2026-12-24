"""Steps for the hand-off code scenarios (change identity-sso-handoff).

API steps drive the gateway; handler steps drive the buyer and seller Next apps over plain HTTP
(no redirect following) so headers, cookies and Location are asserted exactly; browser steps drive
the real pages. Persisted state is read back from identity_db (read only) and QueryAuditLog.
"""

from __future__ import annotations

import re
import time

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.constants import legal_versions as legal
from src.core.base_page import wait_streamed
from tests.e2e.support import handoff_support as ho
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

SETTINGS = get_settings()
CONFIRM_TEXT = "Tiếp tục với tài khoản"


def X(world: World) -> dict:
    return world.state.extra


def user(world: World) -> dict:
    return X(world)["u"]


def _remember_mint(world: World, out: ho.Outcome) -> None:
    x = X(world)
    stamp = out.date or time.time()
    x.setdefault("first_mint_at", stamp)
    x["minted_at"] = stamp


def _fresh(world: World, app: str, owner: dict | None = None) -> str:
    owner = owner or user(world)
    out = ho.mint(owner["token"], app)
    _remember_mint(world, out)
    code = ho.minted_code(out)
    X(world)["code"] = code
    X(world)["code_app"] = app
    return code


def _new_session_owner(world: World, role: str, username: str | None = None) -> dict:
    if username is None:
        owner = ho.new_user(role)
    else:
        password = SETTINGS.seed_password
        resp = ue.call(
            ue.REGISTER,
            {"username": username, "password": password, "role": role, **legal.versions()},
        )
        owner = {"username": username, "password": password, "role": role}
        if resp.status_code != 200:
            assert (
                ue.login_raw(username, password).status_code == 200
            ), f"cannot sign in {username[:20]}"
        owner.update(ue.login(owner))
    obs = ue.login(owner)
    x = X(world)
    x["u"] = owner
    x["obs"] = obs["token"]
    x["baseline"] = ue.active_session_count(obs["token"])
    return owner




# ── users and codes ──────────────────────────────────────────────────────────
@given("a signed-in buyer")
@when("a signed-in buyer")
@then("a signed-in buyer")
def signed_in_buyer(world: World) -> None:
    _new_session_owner(world, "buyer")


def _settle(page) -> None:
    page.wait_for_load_state("load")
    wait_streamed(page)


@given(parsers.parse("a signed-in buyer named mallory with a fresh seller-target code"))
@when(parsers.parse("a signed-in buyer named mallory with a fresh seller-target code"))
@then(parsers.parse("a signed-in buyer named mallory with a fresh seller-target code"))
def mallory(world: World) -> None:
    owner = _new_session_owner(world, "buyer")
    _fresh(world, ho.SELLER, owner)


@given("a signed-in buyer who is a seller on the buyer app")
@when("a signed-in buyer who is a seller on the buyer app")
@then("a signed-in buyer who is a seller on the buyer app")
def seller_on_buyer_app(world: World) -> None:
    owner = _new_session_owner(world, "seller")
    world.context.add_cookies(
        [{"name": "session", "value": owner["token"], "url": SETTINGS.base_url}]
    )
    X(world)["buyer_session_cookie"] = owner["token"]


@given("a signed-in seller named bob who holds seller cookies")
@when("a signed-in seller named bob who holds seller cookies")
@then("a signed-in seller named bob who holds seller cookies")
def bob(world: World) -> None:
    owner = ho.new_user("seller", "bob")
    X(world)["bob"] = owner
    X(world)["bob_cookies"] = {"seller_session": owner["token"], "seller_refresh": owner["refresh"]}


@given("a fresh seller-target code of the buyer")
@when("a fresh seller-target code of the buyer")
@then("a fresh seller-target code of the buyer")
def fresh_seller_code(world: World) -> None:
    _fresh(world, ho.SELLER)


# ── peek ─────────────────────────────────────────────────────────────────────


@given("the code is still unredeemed in the table")
@when("the code is still unredeemed in the table")
@then("the code is still unredeemed in the table")
@given("the code stays unredeemed in the table")
@when("the code stays unredeemed in the table")
@then("the code stays unredeemed in the table")
def unredeemed(world: World) -> None:
    assert ho.redeemed_at_is_null(X(world)["code"])


@given("the code is redeemed")
@when("the code is redeemed")
@then("the code is redeemed")
def redeemed(world: World) -> None:
    deadline = time.time() + 10
    while time.time() < deadline:
        if not ho.redeemed_at_is_null(X(world)["code"]):
            return
        time.sleep(0.3)
    raise AssertionError("code was never redeemed")


# ── handler over HTTP ────────────────────────────────────────────────────────
@given(
    parsers.parse('the {app} app receives GET "/auth/handoff" for the code with next "{next_path}"')
)
@when(
    parsers.parse('the {app} app receives GET "/auth/handoff" for the code with next "{next_path}"')
)
@then(
    parsers.parse('the {app} app receives GET "/auth/handoff" for the code with next "{next_path}"')
)
def get_handoff(world: World, app: str, next_path: str) -> None:
    x = X(world)
    with ho.app_client() as client:
        x["resp"] = client.get(ho.handoff_url(app, x["code"], next_path))
    if app == "seller" and x["resp"].status_code == 200:
        forms = [f for f in ho.parse_page(x["resp"].text).forms if f["method"] == "post"]
        if forms:
            x["fields_key"] = (app, x["code"], next_path)
            x["fields"] = dict(forms[0]["fields"])


@given(parsers.parse('the HTML holds "{escaped}" and no executable script element for the name'))
@when(parsers.parse('the HTML holds "{escaped}" and no executable script element for the name'))
@then(parsers.parse('the HTML holds "{escaped}" and no executable script element for the name'))
def escaped(world: World, escaped: str) -> None:
    html = X(world)["resp"].text
    assert X(world)["resp"].status_code == 200
    assert escaped in html
    assert "<script>alert(1)</script>" not in html


@given(
    parsers.parse('the admin app receives GET "/auth/handoff" for the code with next "{next_path}"')
)
@when(
    parsers.parse('the admin app receives GET "/auth/handoff" for the code with next "{next_path}"')
)
@then(
    parsers.parse('the admin app receives GET "/auth/handoff" for the code with next "{next_path}"')
)
def admin_get(world: World, next_path: str) -> None:
    get_handoff(world, "admin", next_path)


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
    assert _seller_cookies(world).get("seller_session")
    assert "code=" not in world.page.url
