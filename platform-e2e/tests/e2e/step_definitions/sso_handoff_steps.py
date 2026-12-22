"""Steps for the hand-off code scenarios (change identity-sso-handoff).

API steps drive the gateway; handler steps drive the buyer and seller Next apps over plain HTTP
(no redirect following) so headers, cookies and Location are asserted exactly; browser steps drive
the real pages. Persisted state is read back from identity_db (read only) and QueryAuditLog.
"""

from __future__ import annotations

import json
import re
import time
from datetime import datetime
from urllib.parse import unquote, urlparse

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.constants import legal_versions as legal
from src.core.base_page import wait_streamed
from tests.e2e.support import audit_support as aud
from tests.e2e.support import handoff_support as ho
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

SETTINGS = get_settings()
CONFIRM_TEXT = "Tiếp tục với tài khoản"
SELLER_COOKIES = ("seller_session", "seller_refresh")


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


def _path(location: str) -> str:
    parsed = urlparse(location)
    return parsed.path + (f"?{parsed.query}" if parsed.query else "")


def _expect_failure(out: ho.Outcome, code: str) -> None:
    assert not out.ok, f"expected failure {code}, call succeeded: {out.body}"
    assert out.code == code, f"expected {code}, got {out.status} {out.code} {out.message!r}"


def _form_for(world: World, app: str, code: str, next_path: str) -> dict[str, str]:
    x = X(world)
    key = (app, code, next_path)
    if x.get("fields_key") == key:
        return dict(x["fields"])
    fields = ho.confirmation_fields(app, code, next_path)
    x["fields_key"] = key
    x["fields"] = dict(fields)
    return dict(fields)


def _expires(out_body: dict) -> float:
    raw = out_body.get("expiresAt")
    assert raw, f"expiresAt missing: {out_body}"
    return datetime.fromisoformat(raw.replace("Z", "+00:00")).timestamp()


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


@given("a signed-in seller on the seller app")
@when("a signed-in seller on the seller app")
@then("a signed-in seller on the seller app")
def seller_on_seller_app(world: World) -> None:
    owner = _new_session_owner(world, "seller")
    world.context.add_cookies(
        [{"name": "seller_session", "value": owner["token"], "url": SETTINGS.seller_base_url}]
    )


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


@given("team-audit is stopped")
@when("team-audit is stopped")
@then("team-audit is stopped")
def audit_stopped(world: World) -> None:
    aud.stop_audit(world)


@given("team-audit is started again")
@when("team-audit is started again")
@then("team-audit is started again")
def audit_started(world: World) -> None:
    aud.start_audit(world)


@given("the source session is logged out")
@when("the source session is logged out")
@then("the source session is logged out")
def source_logout(world: World) -> None:
    ho.revoke_source(user(world))


# ── mint ─────────────────────────────────────────────────────────────────────
@given("the buyer mints a code for the seller app")
@when("the buyer mints a code for the seller app")
@then("the buyer mints a code for the seller app")
@given("the buyer mints a code for the seller app with the still-valid access token")
@when("the buyer mints a code for the seller app with the still-valid access token")
@then("the buyer mints a code for the seller app with the still-valid access token")
def mint_seller(world: World) -> None:
    out = ho.mint(user(world)["token"])
    _remember_mint(world, out)
    X(world)["out"] = out
    if out.ok:
        X(world)["code"] = out.body.get("code", "")


@given("the mint succeeds with a 43-character base64url code")
@when("the mint succeeds with a 43-character base64url code")
@then("the mint succeeds with a 43-character base64url code")
def mint_ok(world: World) -> None:
    out = X(world)["out"]
    assert out.ok, f"mint failed: {out.status} {out.body}"
    assert ho.CODE_RE.match(out.body.get("code", "")), f"bad code shape: {out.body}"


@given("the code expires 60 seconds after the gateway clock")
@when("the code expires 60 seconds after the gateway clock")
@then("the code expires 60 seconds after the gateway clock")
def ttl_60(world: World) -> None:
    out = X(world)["out"]
    assert out.date, "gateway sent no Date header"
    delta = _expires(out.body) - out.date
    assert abs(delta - ho.TTL_S) <= 2, f"expires_at is {delta}s after the gateway clock"


@given(
    "the hand-off table holds one row keyed by the SHA-256 of the code and no row contains the plaintext"
)
@when(
    "the hand-off table holds one row keyed by the SHA-256 of the code and no row contains the plaintext"
)
@then(
    "the hand-off table holds one row keyed by the SHA-256 of the code and no row contains the plaintext"
)
def table_hash_only(world: World) -> None:
    code = X(world)["code"]
    assert ho.rows_with_hash(code) == 1
    assert ho.rows_containing_plaintext(code) == 0


@given("the hand-off table holds no row for the buyer")
@when("the hand-off table holds no row for the buyer")
@then("the hand-off table holds no row for the buyer")
def no_row(world: World) -> None:
    assert ho.rows_for(user(world)["id"]) == 0


@given(parsers.parse('team-audit holds one "{action}" entry for the buyer'))
@when(parsers.parse('team-audit holds one "{action}" entry for the buyer'))
@then(parsers.parse('team-audit holds one "{action}" entry for the buyer'))
def one_entry(world: World, action: str) -> None:
    found = ho.audit_entries(world, user(world)["id"], action)
    assert len(found) == 1, f"expected one {action} entry, got {found}"
    X(world)["entry"] = found[0]


def _entry_is_clean(world: World) -> dict:
    entry = X(world)["entry"]
    blob = json.dumps(entry.get("metadata") or {})
    from tests.e2e.flows import session_id_of

    for secret in ho.forbidden_forms(X(world)["code"], "", session_id_of(user(world)["token"])):
        if secret:
            assert secret not in blob, f"audit metadata leaks a secret: {blob}"
    return entry


@given('that entry names the seller app with result "ok" and carries no code, hash or sid')
@when('that entry names the seller app with result "ok" and carries no code, hash or sid')
@then('that entry names the seller app with result "ok" and carries no code, hash or sid')
def entry_redeem(world: World) -> None:
    entry = _entry_is_clean(world)
    values = [str(v).lower() for v in (entry.get("metadata") or {}).values()]
    assert any("seller" in v for v in values), f"target app missing from metadata: {entry}"
    assert "ok" in values, f"result ok missing from metadata: {entry}"
    assert entry.get("actorId") == user(world)["id"]


@given(parsers.parse('the call fails with "{code}"'))
@when(parsers.parse('the call fails with "{code}"'))
@then(parsers.parse('the call fails with "{code}"'))
def call_fails(world: World, code: str) -> None:
    _expect_failure(X(world)["out"], code)


@given(parsers.parse('the last call is 401 "{code}"'))
@when(parsers.parse('the last call is 401 "{code}"'))
@then(parsers.parse('the last call is 401 "{code}"'))
def last_call_401(world: World, code: str) -> None:
    out = X(world)["out"]
    assert out.status == 401 and out.code == code, f"got {out.status} {out.code} {out.message!r}"


@given("a mint for the seller app by the same buyer then succeeds")
@when("a mint for the seller app by the same buyer then succeeds")
@then("a mint for the seller app by the same buyer then succeeds")
def mint_control(world: World) -> None:
    ho.minted_code(ho.mint(user(world)["token"]))


# ── peek ─────────────────────────────────────────────────────────────────────
@given("the code then redeems successfully")
@when("the code then redeems successfully")
@then("the code then redeems successfully")
@given("the code redeems successfully within its TTL")
@when("the code redeems successfully within its TTL")
@then("the code redeems successfully within its TTL")
@given("the code still redeems through the gateway")
@when("the code still redeems through the gateway")
@then("the code still redeems through the gateway")
def code_redeems(world: World) -> None:
    out = ho.redeem(X(world)["code"], X(world).get("code_app", ho.SELLER))
    assert out.ok, f"redeem failed: {out.status} {out.body}"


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


# ── invalid code families ────────────────────────────────────────────────────
# ── redeem ───────────────────────────────────────────────────────────────────
@given("the code is redeemed for the seller app")
@when("the code is redeemed for the seller app")
@then("the code is redeemed for the seller app")
@given("an anonymous caller redeems the code through the gateway")
@when("an anonymous caller redeems the code through the gateway")
@then("an anonymous caller redeems the code through the gateway")
def redeem_seller(world: World) -> None:
    x = X(world)
    out = ho.redeem(x["code"])
    x["out"] = out
    if out.ok:
        x["derived"] = out.body.get("result") or {}


@given("the code is redeemed for the seller app again")
@when("the code is redeemed for the seller app again")
@then("the code is redeemed for the seller app again")
def redeem_again(world: World) -> None:
    X(world)["out"] = ho.redeem(X(world)["code"])


@given("the redeem returns an access token and a refresh token")
@when("the redeem returns an access token and a refresh token")
@then("the redeem returns an access token and a refresh token")
def redeem_tokens(world: World) -> None:
    out = X(world)["out"]
    result = ho.result_of(out)
    assert result.get("token") and result.get("refreshToken"), f"tokens missing: {list(result)}"


@given("the new session's sid differs from the source sid")
@when("the new session's sid differs from the source sid")
@then("the new session's sid differs from the source sid")
def sid_differs(world: World) -> None:
    from tests.e2e.flows import session_id_of

    derived = session_id_of(X(world)["derived"]["token"])
    assert derived and derived != session_id_of(user(world)["token"])


@given("the source session still refreshes normally")
@when("the source session still refreshes normally")
@then("the source session still refreshes normally")
def source_refreshes(world: World) -> None:
    assert ho.refresh(user(world)["refresh"]).ok


@given("the derived session still refreshes successfully")
@when("the derived session still refreshes successfully")
@then("the derived session still refreshes successfully")
def derived_refreshes(world: World) -> None:
    out = ho.refresh(X(world)["derived"]["refreshToken"])
    assert out.ok, f"derived session cannot refresh: {out.status} {out.body}"


@given(parsers.parse("the buyer's active sessions changed by {delta:d}"))
@when(parsers.parse("the buyer's active sessions changed by {delta:d}"))
@then(parsers.parse("the buyer's active sessions changed by {delta:d}"))
def sessions_delta(world: World, delta: int) -> None:
    now = ue.active_session_count(X(world)["obs"])
    assert (
        now - X(world)["baseline"] == delta
    ), f"active sessions {X(world)['baseline']} -> {now}, want {delta:+d}"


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


def _submit(world: World, next_path: str, headers: dict[str, str], host: str | None = None) -> None:
    x = X(world)
    fields = _form_for(world, "seller", x["code"], next_path)
    if "next" in fields:
        fields["next"] = next_path
    sent = dict(headers)
    if host:
        sent["Host"] = host
    x["resp"] = ho.post_handoff("seller", fields, sent)


@given(
    parsers.parse(
        'the confirmation form of the seller app is submitted from its own origin with next "{next_path}"'
    )
)
@when(
    parsers.parse(
        'the confirmation form of the seller app is submitted from its own origin with next "{next_path}"'
    )
)
@then(
    parsers.parse(
        'the confirmation form of the seller app is submitted from its own origin with next "{next_path}"'
    )
)
def submit_own_origin(world: World, next_path: str) -> None:
    _submit(world, next_path, ho.own_origin_headers("seller"))


@given(parsers.parse('the response is a 303 to "{location}"'))
@when(parsers.parse('the response is a 303 to "{location}"'))
@then(parsers.parse('the response is a 303 to "{location}"'))
def is_303(world: World, location: str) -> None:
    resp = X(world)["resp"]
    assert resp.status_code == 303, f"expected 303, got {resp.status_code}"
    assert unquote(_path(ho.location_of(resp))) == location, ho.location_of(resp)


@given("the response sets seller_session and seller_refresh cookies")
@when("the response sets seller_session and seller_refresh cookies")
@then("the response sets seller_session and seller_refresh cookies")
def sets_seller_cookies(world: World) -> None:
    cookies = ho.cookies_set(X(world)["resp"])
    for name in SELLER_COOKIES:
        assert cookies.get(name), f"{name} not set, got {list(cookies)}"


@given(parsers.parse('the response has Referrer-Policy "{value}"'))
@when(parsers.parse('the response has Referrer-Policy "{value}"'))
@then(parsers.parse('the response has Referrer-Policy "{value}"'))
def referrer_policy(world: World, value: str) -> None:
    assert X(world)["resp"].headers.get("referrer-policy") == value


@given("the Location contains no code")
@when("the Location contains no code")
@then("the Location contains no code")
def location_no_code(world: World) -> None:
    location = ho.location_of(X(world)["resp"])
    assert X(world)["code"] not in location and "code=" not in location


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


# ── access logs of the buyer app ─────────────────────────────────────────────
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


@given("the browser reaches the buyer app confirmation page")
@when("the browser reaches the buyer app confirmation page")
@then("the browser reaches the buyer app confirmation page")
def buyer_confirmation(world: World) -> None:
    expect(world.page.get_by_text(re.compile(CONFIRM_TEXT))).to_be_visible(timeout=15_000)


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


@given("the seller clicks the link to the buyer storefront")
@when("the seller clicks the link to the buyer storefront")
@then("the seller clicks the link to the buyer storefront")
def click_buyer_storefront(world: World) -> None:
    page = world.page
    page.goto(f"{SETTINGS.seller_base_url}/seller")
    _settle(page)
    target = page.get_by_role(
        "link", name=re.compile("mua sắm|người mua|storefront|cửa hàng|trang chủ", re.I)
    ).first
    expect(target).to_be_visible(timeout=15_000)
    target.click()
    page.wait_for_url(re.compile(re.escape(SETTINGS.base_url)), timeout=20_000)


@given("the browser ends on the buyer app signed in")
@when("the browser ends on the buyer app signed in")
@then("the browser ends on the buyer app signed in")
def ends_on_buyer(world: World) -> None:
    page = world.page
    page.wait_for_url(
        lambda url: url.startswith(SETTINGS.base_url) and "/auth/handoff" not in url, timeout=20_000
    )
    expect(page.get_by_role("button", name="Đăng xuất")).to_be_visible(timeout=15_000)


@given("the session cookie is set and the URL holds no code")
@when("the session cookie is set and the URL holds no code")
@then("the session cookie is set and the URL holds no code")
def buyer_cookie_set(world: World) -> None:
    names = {c["name"] for c in world.context.cookies(SETTINGS.base_url)}
    assert "session" in names
    assert "code=" not in world.page.url


@given("the hand-off link is opened and confirmed in a browser")
@when("the hand-off link is opened and confirmed in a browser")
@then("the hand-off link is opened and confirmed in a browser")
def open_and_confirm(world: World) -> None:
    x = X(world)
    world.page.goto(ho.handoff_url("seller", x["code"], "/seller"))
    expect(world.page.get_by_text(re.compile(CONFIRM_TEXT))).to_be_visible(timeout=15_000)
    _confirm_button(world).click()
    _settle(world.page)


@given("the same hand-off URL is opened in a fresh browser context")
@when("the same hand-off URL is opened in a fresh browser context")
@then("the same hand-off URL is opened in a fresh browser context")
def open_fresh_context(world: World) -> None:
    x = X(world)
    ctx = world.context.browser.new_context()
    world._cleanups.append(ctx.close)
    page = ctx.new_page()
    page.goto(ho.handoff_url("seller", x["code"], "/seller"))
    _settle(page)
    x["fresh_page"], x["fresh_ctx"] = page, ctx


@given("the seller app shows its login form and sets no seller_session cookie")
@when("the seller app shows its login form and sets no seller_session cookie")
@then("the seller app shows its login form and sets no seller_session cookie")
def shows_login(world: World) -> None:
    x = X(world)
    expect(_login_form(x["fresh_page"])).to_be_visible(timeout=15_000)
    names = {c["name"]: c["value"] for c in x["fresh_ctx"].cookies(SETTINGS.seller_base_url)}
    assert not names.get("seller_session"), "seller_session must not be set"
