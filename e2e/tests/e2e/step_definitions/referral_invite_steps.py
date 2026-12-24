"""Steps for frontend/referral_invite.feature (change: frontend-referral-invite).

Black-box: /s/<shortCode> is requested over HTTP without following redirects, register and redeem
are driven in the browser, and attribution / reward state is read back through the gateway reads
the referral page itself renders (GetMyReferral, ListReferralRewards).
"""

from __future__ import annotations

import re
import time
from collections.abc import Callable
from typing import Any
from urllib.parse import parse_qs, quote, urlsplit
from zoneinfo import ZoneInfo

from playwright.sync_api import Locator, expect
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.api.services import (
    AuthService,
)
from src.api.services.referral_service import ReferralService
from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages.register_page import RegisterPage
from src.utils import data as fake
from tests.e2e.support import d2_support as d2
from tests.e2e.support.world import World

SETTINGS = get_settings()
BASE = SETTINGS.base_url.rstrip("/")
CODE_RE = re.compile(r"^[A-Za-z0-9_-]{1,32}$")
ATTRIBUTION_WAIT_S = 45
SETTLE_S = 4
HCM = ZoneInfo("Asia/Ho_Chi_Minh")


def _x(world: World) -> dict[str, Any]:
    return world.state.extra


def _until(fn: Callable[[], Any], *, timeout_s: float, what: str, interval_s: float = 1.0) -> Any:
    deadline = time.monotonic() + timeout_s
    last: Any = None
    while time.monotonic() < deadline:
        last = fn()
        if last:
            return last
        time.sleep(interval_s)
    raise AssertionError(f"timed out after {timeout_s:.0f}s waiting for {what} (last={last!r})")


def _int(value: Any) -> int:
    return int(value or 0)


def _new_buyer() -> tuple[str, str]:
    username = fake.unique_username("ri_buyer")
    return username, AuthService().register(username, SETTINGS.seed_password, "buyer")


def _referral(token: str) -> dict[str, Any]:
    return ReferralService(token=token).get_my_referral()


def _code_of(token: str) -> str:
    svc = ReferralService(token=token)
    code = svc.get_my_referral().get("code", "")
    if not code:
        code = svc.create_referral_code().get("code", "")
    assert code, "no referral code available for the buyer"
    return code


def _invited(token: str) -> int:
    return _int(_referral(token).get("invitedCount"))


def _make_inviter(world: World, label: str) -> dict[str, Any]:
    username, token = _new_buyer()
    inviter = {
        "username": username,
        "token": token,
        "code": _code_of(token),
    }
    inviter["base"] = _invited(token)
    _x(world)[label] = inviter
    return inviter


def _inviter(world: World, label: str = "ri_inviter") -> dict[str, Any]:
    return _x(world)[label]


def _goto(world: World, route: str) -> None:
    goto_streamed(world.page, f"{BASE}{route}")


def _submit_register(world: World, route: str, username: str | None = None) -> str:
    _goto(world, route)
    name = username or fake.unique_username("ri_user")
    RegisterPage(world.page).register(name, SETTINGS.seed_password)
    _x(world)["ri_username"] = name
    return name


def _wait_path(world: World, path: str) -> None:
    world.page.wait_for_url(lambda url: urlsplit(url).path == path, timeout=timeouts.NAVIGATION)
    world.page.wait_for_load_state("networkidle")


def _rises(world: World, label: str) -> None:
    inviter = _inviter(world, label)
    _until(
        lambda: _invited(inviter["token"]) == inviter["base"] + 1,
        timeout_s=ATTRIBUTION_WAIT_S,
        what=f"{label} invited count to rise by 1 from {inviter['base']}",
    )


def _toast(world: World, text: str) -> Locator:
    return world.page.get_by_role("status").filter(has_text=text)


def _shop(world: World) -> dict[str, Any]:
    ex = _x(world)
    if "ri_shop" not in ex:
        ex["ri_shop"] = d2.seed_shop()
    return ex["ri_shop"]


# ── shared givens ─────────────────────────────────────────────────────────────
@given("an inviter with a referral code")
def inviter_with_code(world: World) -> None:
    _make_inviter(world, "ri_inviter")


@given("a seller with a published listing")
def seller_with_listing(world: World) -> None:
    _shop(world)


# ── S1 / S4 ────────────────────────────────────────────────────────────────────
@then(parsers.parse('the toast "{text}" is shown'))
def toast_shown(world: World, text: str) -> None:
    expect(_toast(world, text).first).to_be_visible(timeout=timeouts.DEFAULT)


@then(parsers.parse('the visitor is on the login page with returnUrl "{expected}"'))
def on_login_with_return(world: World, expected: str) -> None:
    query = parse_qs(urlsplit(world.page.url).query)
    assert query.get("returnUrl") == [expected], world.page.url


# ── register ──────────────────────────────────────────────────────────────────
@when("a visitor registers on the register page opened with the inviter's code as ref")
def register_with_ref(world: World) -> None:
    _submit_register(world, f"/register?ref={quote(_inviter(world)['code'])}")


@then("the visitor lands on the home page")
def lands_home(world: World) -> None:
    _wait_path(world, "/")


@then("the inviter's invited count rises by 1")
def inviter_rises(world: World) -> None:
    _rises(world, "ri_inviter")
