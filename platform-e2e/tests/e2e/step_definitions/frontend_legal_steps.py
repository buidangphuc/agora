"""Steps for the frontend-legal-pages features (legal_pages, legal_signup, legal_reacceptance,
consent_banner_ledger). Black box: HTTP and the browser for the shell, the gateway for the ledger
(PrivacyService.ListMyConsents) and the team-gateway log for "calls the gateway received".

Shared with identity-legal-consent: ledger paging, the identity_db helper and the
"consent table is temporarily unavailable" fault and changed-versions steps are imported from
legal_consent_steps, not copied.
"""

from __future__ import annotations

import time
from urllib.parse import unquote, urlsplit

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.constants import PageName, timeouts
from src.constants import legal_versions as legal
from src.pages import RegisterPage
from src.utils import data as fake
from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.step_definitions.legal_consent_steps import (  # noqa: F401
    PERSONALIZATION,
    PRIVACY,
    TERMS,
    _all_records,
    _psql,
)
from tests.e2e.support import legal_ui_support as lu
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

ANALYTICS = "CONSENT_PURPOSE_ANALYTICS"
MARKETING = "CONSENT_PURPOSE_MARKETING"
CONSENT_COOKIE = "agora_consent"


def _x(world: World) -> dict:
    return world.state.extra.setdefault("legal_ui", {})


def _base(world: World) -> str:
    return world.settings.base_url


def _nav(world: World, path: str) -> None:
    world.page.goto(_base(world) + path, wait_until="domcontentloaded")
    world.page.wait_for_load_state("load", timeout=timeouts.NAVIGATION)


def _idle(world: World) -> None:
    world.page.wait_for_load_state("networkidle", timeout=timeouts.NAVIGATION)


def _count(world: World, procedure: str) -> int:
    lu.settle_gateway_log()
    return lu.gateway_calls(procedure, _x(world)["since"])


def _start_window(world: World) -> None:
    _x(world)["since"] = lu.mark()


def _sign_in(world: World, user: dict) -> None:
    world.context.add_cookies(session_cookies(world.settings, user["token"]))
    _x(world)["user"] = user
    _x(world)["baseline_rows"] = len(_all_records(user["token"]))


def _reaccept_dialog(world: World):
    return (
        world.page.get_by_role("dialog")
        .filter(has=world.page.get_by_role("button", name="Đồng ý", exact=True))
        .filter(has=world.page.get_by_role("button", name="Đăng xuất", exact=True))
    )


def _banner(world: World):
    return world.page.get_by_role("dialog").filter(has_text="Tùy chọn cookie")


def _consent_cookie(world: World) -> str:
    for c in world.context.cookies(_base(world)):
        if c["name"] == CONSENT_COOKIE:
            return unquote(c["value"])
    return ""


# ── legal pages ──────────────────────────────────────────────────────────────
@when("an anonymous visitor requests each of the seven legal slugs")
def request_all(world: World) -> None:
    _x(world)["resps"] = {s: lu.get(_base(world), "/" + s) for s in lu.SLUGS}


@then("each response is 200")
def each_200(world: World) -> None:
    bad = {s: r.status_code for s, r in _x(world)["resps"].items() if r.status_code != 200}
    assert not bad, bad


@then("the sitemap contains exactly those 7 legal URLs")
def sitemap_exact(world: World) -> None:
    urls = lu.sitemap_legal_urls(_base(world))
    slugs = sorted(u.rstrip("/").rsplit("/", 1)[-1] for u in urls)
    assert slugs == sorted(lu.SLUGS), slugs


# ── footer ───────────────────────────────────────────────────────────────────
def _path(href: str) -> str:
    return urlsplit(href).path.rstrip("/") or "/"


# ── sign-up ──────────────────────────────────────────────────────────────────
def _fill_register(
    world: World, *, terms: bool = True, privacy: bool = True, submit: bool = True
) -> str:
    username = fake.unique_username("legal_ui")
    _x(world)["username"] = username
    _start_window(world)
    page: RegisterPage = world.get_page(PageName.REGISTER)  # type: ignore[assignment]
    page.register(
        username,
        get_settings().seed_password,
        "buyer",
        accept_terms=terms,
        accept_privacy=privacy,
        submit=submit,
    )
    return username


@then("the Terms and Privacy checkboxes are unchecked and link to their pages in a new tab")
def boxes_unchecked(world: World) -> None:
    page: RegisterPage = world.get_page(PageName.REGISTER)  # type: ignore[assignment]
    page.wait_until_interactive(page.submit_button)
    expect(page.terms_checkbox).not_to_be_checked()
    expect(page.privacy_checkbox).not_to_be_checked()
    form = world.page.locator("form")
    for slug in ("dieu-khoan-su-dung", "chinh-sach-bao-mat"):
        link = form.locator(f'a[href$="/{slug}"]')
        expect(link).to_have_count(1)
        assert link.get_attribute("target") == "_blank", slug


@when("the visitor submits the register form with both boxes checked")
def submit_both(world: World) -> None:
    _fill_register(world)


@then(
    parsers.parse(
        'ListMyConsents for the new user returns the TERMS and PRIVACY_POLICY records at the current versions with source "{source}"'
    )
)
def two_rows(world: World, source: str) -> None:
    user = ue.login({"username": _x(world)["username"], "password": get_settings().seed_password})
    rows = _all_records(user["token"])
    assert len(rows) == 2, rows
    by = {r["purpose"]: r for r in rows}
    assert set(by) == {TERMS, PRIVACY}, rows
    assert (
        by[TERMS]["version"] == legal.CURRENT_TERMS
        and by[PRIVACY]["version"] == legal.CURRENT_PRIVACY
    ), rows
    assert all(r["source"] == source and r.get("granted") is True for r in rows), rows


# ── re-acceptance ────────────────────────────────────────────────────────────
@given("a legacy user without TERMS or PRIVACY_POLICY consent rows is signed in")
def legacy_user(world: World) -> None:
    user = ue.register_user("buyer", "legal_legacy")
    _psql(f"DELETE FROM consents WHERE user_id = '{user['id']}';")
    assert _all_records(user["token"]) == [], "legacy seed left consent rows behind"
    _sign_in(world, user)


@given("a user registered at the current versions is signed in")
def current_user(world: World) -> None:
    _sign_in(world, ue.register_user("buyer", "legal_current"))


@when("the user loads the home page")
def user_home(world: World) -> None:
    _start_window(world)
    _nav(world, "/")


@when("the user reloads the page")
def reload(world: World) -> None:
    world.page.reload(wait_until="domcontentloaded")
    _idle(world)


@then('the re-acceptance dialog with "Đồng ý" and "Đăng xuất" is visible')
def dialog_visible(world: World) -> None:
    expect(_reaccept_dialog(world)).to_be_visible(timeout=timeouts.NAVIGATION)


@when('the user clicks "Đồng ý" in the re-acceptance dialog')
def click_accept(world: World) -> None:
    _x(world)["accept_at"] = time.monotonic()
    _reaccept_dialog(world).get_by_role("button", name="Đồng ý", exact=True).click()


@then("the re-acceptance dialog closes within 1 second")
def dialog_closes(world: World) -> None:
    expect(_reaccept_dialog(world)).to_be_hidden(timeout=1000)


@then("no re-acceptance dialog shows")
def no_dialog(world: World) -> None:
    _idle(world)
    expect(_reaccept_dialog(world)).to_have_count(0)


@then(parsers.parse("the gateway received {n:d} RecordConsent call"))
def record_calls(world: World, n: int) -> None:
    assert _count(world, lu.RECORD_PROC) == n


@then(
    parsers.parse(
        'the ledger holds TERMS and PRIVACY_POLICY records at the current versions with source "{source}"'
    )
)
def ledger_accepted(world: World, source: str) -> None:
    token = _x(world)["user"]["token"]
    rows = _all_records(token)
    newest = {}
    for r in rows:
        newest.setdefault(r["purpose"], r)
    assert (
        newest[TERMS]["version"] == legal.CURRENT_TERMS
        and newest[PRIVACY]["version"] == legal.CURRENT_PRIVACY
    ), rows
    assert newest[TERMS]["source"] == source and newest[PRIVACY]["source"] == source, rows
    assert newest[TERMS].get("granted") is True and newest[PRIVACY].get("granted") is True, rows


# ── banner ───────────────────────────────────────────────────────────────────
@given(
    parsers.parse(
        'a user registered at the current versions is signed in with the consent cookie "{value}"'
    )
)
def user_with_cookie(world: World, value: str) -> None:
    user = ue.register_user("buyer", "legal_banner")
    world.context.add_cookies(
        [
            {
                "name": CONSENT_COOKIE,
                "value": f"v=1&{value}&ts={int(time.time())}",
                "url": _base(world),
            }
        ]
    )
    _sign_in(world, user)


@when(
    'the user opens the banner from "Cài đặt cookie", turns on "Cá nhân hóa" and clicks "Lưu lựa chọn"'
)
def open_and_save(world: World) -> None:
    _start_window(world)
    _nav(world, "/")
    link = world.page.get_by_role("button", name="Cài đặt cookie").or_(
        world.page.get_by_role("link", name="Cài đặt cookie")
    )
    link.first.click()
    expect(_banner(world)).to_be_visible(timeout=timeouts.NAVIGATION)
    box = _banner(world).get_by_label("Cá nhân hóa")
    if not box.is_checked():
        box.check()
    _banner(world).get_by_role("button", name="Lưu lựa chọn").click()


@then(parsers.parse('the consent cookie holds "{fragment}"'))
def cookie_holds(world: World, fragment: str) -> None:
    deadline = time.monotonic() + 10
    while fragment not in _consent_cookie(world) and time.monotonic() < deadline:
        time.sleep(0.25)
    assert fragment in _consent_cookie(world), _consent_cookie(world)


@then(
    parsers.parse(
        'the newest ledger row is PERSONALIZATION granted with source "{source}" and version "{version}"'
    )
)
def newest_row(world: World, source: str, version: str) -> None:
    deadline = time.monotonic() + 15
    rows: list[dict] = []
    while time.monotonic() < deadline:
        rows = _all_records(_x(world)["user"]["token"])
        if rows and rows[0]["purpose"] == PERSONALIZATION:
            break
        time.sleep(0.5)
    row = rows[0]
    assert row["purpose"] == PERSONALIZATION and row.get("granted") is True, rows
    assert row["source"] == source and row["version"] == version, row


@then(parsers.parse("the ledger gained exactly {n:d} row after the Register rows"))
def ledger_gained(world: World, n: int) -> None:
    rows = _all_records(_x(world)["user"]["token"])
    assert len(rows) - _x(world)["baseline_rows"] == n, rows
