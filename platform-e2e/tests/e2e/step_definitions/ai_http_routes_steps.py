from __future__ import annotations

import hashlib
import os
import subprocess

import httpx
from pytest_bdd import given, parsers, then, when

from tests.e2e.support import apr_support as apr
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support import tax_support as tax
from tests.e2e.support.world import World

COPILOT = "/api/v1/ai/chat-copilot"
DEFAULT_KEYS = (
    "team-ai-service:ai.classify:83f245da1bcaead8711fd273279db20d6cd78c19ae9ed28bf911c18f0c256573,"
    "team-ai-admin:admin|ai.classify:0a7196c2b14008bbb9d4959f7ed61f859292c7b64c706c0c5a701cde5d8bef1b"
)


def _x(world: World) -> dict:
    return world.state.extra


def _token(subject: str) -> str:
    return f"e2e-{subject}-listing-write-token"


def _post(token: str | None, body: dict) -> httpx.Response:
    headers = {"Authorization": f"Bearer {token}"} if token else {}
    return httpx.post(tax.base_url() + COPILOT, json=body, headers=headers, timeout=30.0)


def _recreate_team_ai(keys: str | None) -> None:
    env = dict(os.environ)
    if keys is None:
        env.pop("TEAM_AI_AUTH_API_KEYS", None)
    else:
        env["TEAM_AI_AUTH_API_KEYS"] = keys
    subprocess.run(
        [apr.dc_wrapper(), "up", "-d", "--no-deps", "team-ai"],
        check=True,
        capture_output=True,
        text=True,
        timeout=240,
        env=env,
    )
    pe.wait_healthy(pe.ai_container(), 120)


@given(parsers.parse('team-ai accepts a service key with listing.write for seller "{subject}"'))
def seller_key(world: World, subject: str) -> None:
    digest = hashlib.sha256(_token(subject).encode()).hexdigest()
    base = os.getenv("TEAM_AI_AUTH_API_KEYS") or DEFAULT_KEYS
    previous = os.environ.get("TEAM_AI_AUTH_API_KEYS")
    world.add_cleanup(lambda: _recreate_team_ai(previous))
    _recreate_team_ai(f"{base},{subject}:listing.write:{digest}")


@when("a client posts to the copilot route of team-ai without an Authorization header")
def post_without_token(world: World) -> None:
    _x(world)["http_response"] = _post(None, {"buyer_message": "còn hàng không?"})


@when(
    parsers.parse(
        'the key of "{subject}" posts to the copilot route with seller_id "{other}" and an unknown listing id'
    )
)
def post_other_seller(world: World, subject: str, other: str) -> None:
    _x(world)["http_response"] = _post(
        _token(subject),
        {
            "buyer_message": "còn hàng không?",
            "seller_id": other,
            "listing_id": "e2e-unknown-listing",
        },
    )


@then(parsers.parse("team-ai answers HTTP {status:d}"))
def team_ai_answers(world: World, status: int) -> None:
    resp: httpx.Response = _x(world)["http_response"]
    assert resp.status_code == status, f"expected {status}, got {resp.status_code}: {resp.text}"
