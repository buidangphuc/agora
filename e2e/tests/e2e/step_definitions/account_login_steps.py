"""Steps of change phone-email-login: login, back-off, sweep of suspensions and display name."""

from __future__ import annotations

import time

import httpx
from pytest_bdd import given, then, when

from config.settings import get_settings
from src.constants import gateway_endpoints as ep
from src.models import User
from src.utils import data as fake
from tests.e2e.support import account_email_support as ae
from tests.e2e.support import d2_support as d2
from tests.e2e.support import review_order_support as ros
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

UPDATE_PROFILE = f"{ue.IDENTITY}.AuthService/UpdateMyProfile"
GET_LISTING = "/platform.listing.v1.ListingService/GetListing"

SUSPENDED_S = 25
SWEEP_WAIT_S = 45.0
HIDE_WAIT_S = 20.0
BLOCK_WAIT_S = 45.0
GUESSES = 12


def _x(world: World) -> dict:
    return world.state.extra


def _login(identifier: str, password: str) -> httpx.Response:
    return ue.login_raw(identifier, password)


# ── phone number and address ─────────────────────────────────────────────────
@given("a visitor signed up with a phone number and an address that is not confirmed")
def signed_up(world: World) -> None:
    _x(world)["user"] = ae.register_with_email(ae.unique_email())


@then("the address does not log in")
def address_refused(world: World) -> None:
    user = _x(world)["user"]
    refused = _login(user["email"], user["password"])
    unknown = _login(ae.unique_email(), user["password"])
    assert refused.status_code == httpx.codes.UNAUTHORIZED, refused.text[:200]
    assert refused.json() == unknown.json(), "the answer tells that the address is known"


@when("the mailed link confirms the address")
def confirms(world: World) -> None:
    resp = ae.confirm(ae.link_token(_x(world)["user"]["email"]))
    assert resp.status_code == httpx.codes.OK, f"ConfirmEmail: {resp.status_code} {resp.text[:300]}"


@then(
    "the phone number in every spelling and the address in upper case open sessions of one account"
)
def every_spelling(world: World) -> None:
    user = _x(world)["user"]
    national = user["username"].removeprefix("0")
    spaced = f"{national[:3]} {national[3:6]} {national[6:]}"
    for login in (f"0{national}", f"+84{national}", f"84{national}", f"+84 {spaced}"):
        assert ue.login({"username": login, "password": user["password"]})["id"] == user["id"]
    by_mail = {"username": user["email"].upper(), "password": user["password"]}
    assert ue.login(by_mail)["id"] == user["id"]


# ── back-off ─────────────────────────────────────────────────────────────────
@given("a registered buyer whose password is being guessed")
def guessed_buyer(world: World) -> None:
    phone, password = fake.unique_username(), get_settings().seed_password
    world.service_factory.auth.register(phone, password)
    _x(world)["user"] = {"username": phone, "password": password}


@when("wrong passwords for the buyer arrive without a pause")
def guesses(world: World) -> None:
    phone = _x(world)["user"]["username"]
    _x(world)["codes"] = [ue.code_of(_login(phone, f"wrong-{i}")) for i in range(GUESSES)]


@then("the first five answers are unauthenticated and a later one is resource_exhausted")
def slowed_down(world: World) -> None:
    codes = _x(world)["codes"]
    assert codes[:5] == ["unauthenticated"] * 5, codes
    assert "resource_exhausted" in codes[5:], codes


@then("the right password signs in once the block has ended")
def signs_in_later(world: World) -> None:
    user = _x(world)["user"]
    signed_in = ue.wait_until(
        lambda: _login(user["username"], user["password"]).status_code == httpx.codes.OK,
        BLOCK_WAIT_S,
    )
    assert signed_in, f"still refused after {BLOCK_WAIT_S:.0f}s"


# ── sweep ────────────────────────────────────────────────────────────────────
def _public(listing_id: str) -> bool:
    return ue.call(GET_LISTING, {"id": listing_id}).status_code == httpx.codes.OK


@given("a seller with a public listing")
def seller_with_listing(world: World) -> None:
    shop = d2.seed_shop()
    _x(world)["shop"] = shop
    assert ue.wait_until(lambda: _public(shop["listing_id"]), HIDE_WAIT_S), "setup: not public"


@when("the admin suspends that seller for a few seconds")
def suspends(world: World) -> None:
    seller_id = _x(world)["shop"]["seller_id"]
    resp = ue.set_user_status(world, seller_id, "suspended", "scam", ue.in_future(SUSPENDED_S))
    assert resp.status_code == httpx.codes.OK, f"SetUserStatus: {resp.text[:300]}"


@then("the listing of that seller is hidden from visitors")
def hidden(world: World) -> None:
    listing_id = _x(world)["shop"]["listing_id"]
    assert ue.wait_until(lambda: not _public(listing_id), HIDE_WAIT_S), "the listing stayed public"


@then("the listing is public again although the seller did not log in")
def back_again(world: World) -> None:
    listing_id = _x(world)["shop"]["listing_id"]
    assert ue.wait_until(
        lambda: _public(listing_id), SUSPENDED_S + SWEEP_WAIT_S
    ), "the sweep did not bring the listing back"


# ── display name ─────────────────────────────────────────────────────────────
def _buyer(name: str) -> User:
    username, token = d2.register("buyer")
    if name:
        resp = ue.call(UPDATE_PROFILE, {"displayName": f"  {name} "}, token)
        assert ue.body_of(resp).get("displayName") == name, resp.text[:300]
        assert ae.account(token).get("displayName") == name
    return User(username, get_settings().seed_password, "buyer", token=token)


@given("a buyer who sets a display name and a buyer without one")
def two_buyers(world: World) -> None:
    name = fake.display_name("Người mua thử")
    _x(world).update(name=name, buyers=[_buyer(name), _buyer("")])


def _message_name(shop: dict, buyer: User) -> str:
    thread = ue.call(
        ep.CHAT_GET_OR_CREATE_THREAD,
        {"sellerId": shop["seller_id"], "listingId": shop["listing_id"]},
        buyer.token,
    ).json()["thread"]["id"]
    sent = ue.call(
        ep.CHAT_SEND_MESSAGE, {"threadId": thread, "content": f"hello {time.time()}"}, buyer.token
    )
    assert sent.status_code == httpx.codes.OK, f"SendMessage: {sent.text[:300]}"
    return sent.json()["message"].get("senderName", "")


@when("both buyers review a product and write to its seller")
def both_write(world: World) -> None:
    shop = d2.seed_shop()
    seller = User(shop["username"], get_settings().seed_password, "seller", token=shop["token"])
    _x(world)["written"] = [
        (
            ros.seed_verified_review(world, buyer, seller, shop["listing_id"], 5, "ok").get(
                "userName"
            ),
            _message_name(shop, buyer),
        )
        for buyer in _x(world)["buyers"]
    ]


@then("the review and the message of the first buyer show the display name")
def name_is_shown(world: World) -> None:
    assert _x(world)["written"][0] == (_x(world)["name"], _x(world)["name"])


@then("the review and the message of the second buyer show the neutral labels")
def labels_are_shown(world: World) -> None:
    assert _x(world)["written"][1] == ("Người mua", "Người dùng")
