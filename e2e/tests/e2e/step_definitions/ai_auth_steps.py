"""AI access control, role-token scopes and login history
(change: port-security-hardening; capabilities ai-access-control, auth).

Everything goes through the public gateway (Connect JSON).
"""

from __future__ import annotations

import base64
import json
from typing import Any

import httpx
from pytest_bdd import given, then, when

from config.settings import get_settings
from src.api.services import AuthService, BaseService
from src.api.services.recommendation_service import RecommendationService
from src.utils import data as fake
from tests.e2e.flows import recommendation_flow as recs
from tests.e2e.support.world import World

SETTINGS = get_settings()


def _claims(token: str) -> dict[str, Any]:
    payload = token.split(".")[1]
    payload += "=" * (-len(payload) % 4)
    return json.loads(base64.urlsafe_b64decode(payload))


def _register(role: str, prefix: str) -> tuple[str, str, str]:
    username = fake.unique_username(prefix)
    password = SETTINGS.seed_password
    token = AuthService().register(username, password, role)
    assert token, f"registration of {role} {username} returned no token"
    return username, password, token


def _call(token: str | None, endpoint: str, body: dict[str, Any]) -> httpx.Response:
    svc = BaseService(token=token)
    try:
        return svc.send("POST", endpoint, json_body=body)
    finally:
        svc.close()


def _extra(world: World) -> dict[str, Any]:
    return world.state.extra


# ── ai-access-control ──────────────────────────────────────────────────────


@given("two registered buyers")
def two_buyers(world: World) -> None:
    extra = _extra(world)
    for who in ("a", "b"):
        _, _, token = _register("buyer", f"rec{who}")
        extra[f"{who}_token"], extra[f"{who}_id"] = token, _claims(token)["sub"]
    assert extra["a_id"] != extra["b_id"]


def _recommend_as_a(world: World, user_id: str) -> httpx.Response:
    service = RecommendationService(token=_extra(world)["a_token"])
    try:
        return recs.ask(service, user_id=user_id)
    finally:
        service.close()


@when("buyer A calls Recommend through the gateway naming buyer B's user_id")
def a_recommends_as_b(world: World) -> None:
    _extra(world)["named"] = _recommend_as_a(world, _extra(world)["b_id"])


@then("the answer is the one buyer A gets without naming anyone")
def served_is_a(world: World) -> None:
    named = _extra(world)["named"]
    recs.assert_handled(named)
    own = _recommend_as_a(world, "")
    assert named.status_code == own.status_code, f"{named.text} / {own.text}"
    assert recs.listing_ids(named) == recs.listing_ids(own)


