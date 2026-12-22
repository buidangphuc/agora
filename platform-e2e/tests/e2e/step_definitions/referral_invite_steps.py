"""Steps for frontend/referral_invite.feature (change: frontend-referral-invite).

Black-box: /s/<shortCode> is requested over HTTP without following redirects, register and redeem
are driven in the browser, and attribution / reward state is read back through the gateway reads
the referral page itself renders (GetMyReferral, ListReferralRewards).
"""

from __future__ import annotations

import os
import re
import subprocess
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
from src.api.services.base_service import GatewayError
from src.api.services.referral_service import ReferralService
from src.api.services.sharing_service import SharingService
from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.models import User
from src.pages.register_page import RegisterPage
from src.utils import data as fake
from tests.e2e.flows import login_via_api
from tests.e2e.support import d2_support as d2
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

SETTINGS = get_settings()
BASE = SETTINGS.base_url.rstrip("/")
CODE_RE = re.compile(r"^[A-Za-z0-9_-]{1,32}$")
ATTRIBUTION_WAIT_S = 45
SETTLE_S = 4
CODE_PLACEHOLDER = "Nhập mã của bạn bè"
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


def _short(world: World, short: str, kind: str = "last") -> None:
    ex = _x(world)
    ex["ri_short"] = short
    ex.setdefault("ri_links", {})[kind] = short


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


def _sign_in(world: World, prefix: str = "ri_signed") -> User:
    user = User(
        username=fake.unique_username(prefix), password=SETTINGS.seed_password, role="buyer"
    )
    login_via_api(world, user)
    return user


def _grant_clipboard(world: World) -> None:
    world.context.grant_permissions(["clipboard-read", "clipboard-write"], origin=BASE)


def _open_referral(world: World) -> None:
    _goto(world, "/account/referral")
    expect(world.page.get_by_test_id("referral-code")).to_be_visible(timeout=timeouts.NAVIGATION)


def _toast(world: World, text: str) -> Locator:
    return world.page.get_by_role("status").filter(has_text=text)


def _rewards(token: str) -> list[dict[str, Any]]:
    return ReferralService(token=token).list_referral_rewards(50).get("rewards", [])


def _status(reward: dict[str, Any]) -> str:
    raw = str(reward.get("status", ""))
    for name in ("PENDING", "RELEASED", "VOID"):
        if name in raw:
            return name
    return raw


def _shop(world: World) -> dict[str, Any]:
    ex = _x(world)
    if "ri_shop" not in ex:
        ex["ri_shop"] = d2.seed_shop()
    return ex["ri_shop"]


def _sum(rewards: list[dict[str, Any]], status: str) -> int:
    return sum(_int(r.get("amount")) for r in rewards if _status(r) == status)


# ── shared givens ─────────────────────────────────────────────────────────────
@given("an inviter with a referral code")
def inviter_with_code(world: World) -> None:
    _make_inviter(world, "ri_inviter")


@given("a signed-in inviter with a referral code and clipboard access")
def signed_in_inviter(world: World) -> None:
    user = _sign_in(world, "ri_inviter")
    _x(world)["ri_inviter"] = {
        "username": user.username,
        "token": user.token,
        "code": _code_of(user.token),
        "base": 0,
    }
    _grant_clipboard(world)


@given("a seller with a published listing")
def seller_with_listing(world: World) -> None:
    _shop(world)


# ── S1 / S4 ────────────────────────────────────────────────────────────────────
@when('the buyer opens the referral page and taps "Chia sẻ link mời"')
def tap_share(world: World) -> None:
    _open_referral(world)
    button = world.page.get_by_role("button", name="Chia sẻ link mời")
    RegisterPage(world.page).wait_until_interactive(button)
    button.click()


@then(parsers.parse('the toast "{text}" is shown'))
def toast_shown(world: World, text: str) -> None:
    expect(_toast(world, text).first).to_be_visible(timeout=timeouts.DEFAULT)


@then('the clipboard holds the site origin followed by "/s/" and a short code')
def clipboard_link(world: World) -> None:
    text = world.page.evaluate("navigator.clipboard.readText()")
    match = re.fullmatch(re.escape(BASE) + r"/s/([A-Za-z0-9_-]+)", text)
    assert match, f"clipboard is {text!r}"
    _x(world)["ri_clip_short"] = match.group(1)


@then(
    'that short code resolves to a referral link for the buyer\'s code with utm_source "referral" and utm_medium "invite"'
)
def clipboard_resolves(world: World) -> None:
    inviter = _inviter(world)
    res = SharingService(token=inviter["token"]).resolve_share_link(_x(world)["ri_clip_short"])
    assert res.get("targetType") == "referral", res
    assert res.get("targetId") == inviter["code"], res
    assert res.get("utm") == {"utm_source": "referral", "utm_medium": "invite"}, res


@then(parsers.parse('the visitor is on the login page with returnUrl "{expected}"'))
def on_login_with_return(world: World, expected: str) -> None:
    query = parse_qs(urlsplit(world.page.url).query)
    assert query.get("returnUrl") == [expected], world.page.url


# ── /s/<code> ─────────────────────────────────────────────────────────────────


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


# ── referral page: totals and timeline ─────────────────────────────────────────


# ── redeem ────────────────────────────────────────────────────────────────────
@given(parsers.parse("a signed-in buyer on a referral page with {situation}"))
def buyer_on_referral(world: World, situation: str) -> None:
    user = _sign_in(world, "ri_redeemer")
    ex = _x(world)
    ex["ri_redeemer"] = {"token": user.token, "base": 0}
    _until(
        lambda: _referral_knows(user.token),
        timeout_s=ATTRIBUTION_WAIT_S,
        what="team-referral to record the buyer's registration",
    )
    if situation == "a code already redeemed":
        friend = _make_inviter(world, "ri_friend1")
        _until(
            lambda: _redeem_when_registered(user.token, friend["code"]),
            timeout_s=ATTRIBUTION_WAIT_S,
            what="team-referral to record the buyer's registration and accept the redeem",
        )
    else:
        assert situation == "no earlier redeem", situation
    _open_referral(world)


def _referral_knows(token: str) -> bool:
    user_id = ue.user_id_of(token)
    proc = subprocess.run(
        ["docker", "exec", os.getenv("POSTGRES_CONTAINER", "agora-postgres-1"), "psql",
         "-U", "postgres", "-d", "referral_db", "-At", "-c",
         f"SELECT 1 FROM referral_accounts WHERE user_id = '{user_id}'"],
        capture_output=True, text=True, timeout=30,
    )  # fmt: skip
    return proc.stdout.strip() == "1"


def _redeem_when_registered(token: str, code: str) -> bool:
    try:
        ReferralService(token=token).redeem_referral(code)
    except GatewayError as err:
        if err.status == 400 and "failed_precondition" in err.body and "tài khoản mới" in err.body:
            return False
        raise
    return True


def _redeem(world: World, code: str) -> None:
    field = world.page.get_by_placeholder(CODE_PLACEHOLDER)
    RegisterPage(world.page).wait_until_interactive(field)
    field.fill(code)
    world.page.get_by_role("button", name="Nhập mã").click()


@when("the buyer redeems the inviter's code on the referral page")
def redeem_inviter_code(world: World) -> None:
    _redeem(world, _inviter(world)["code"])


@then(parsers.parse('the redeem success toast "{text}" is shown and the redeem field is empty'))
def redeem_accepted(world: World, text: str) -> None:
    expect(_toast(world, text).first).to_be_visible(timeout=timeouts.DEFAULT)
    expect(world.page.get_by_placeholder(CODE_PLACEHOLDER)).to_have_value(
        "", timeout=timeouts.DEFAULT
    )
