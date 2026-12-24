"""AI access control, role-token scopes, login history and the identity boot guard
(change: port-security-hardening; capabilities ai-access-control, auth, deploy-runtime).

Everything goes through the public gateway (Connect JSON) except the boot-guard scenario,
which runs the real identity image as a black box with `docker run --rm`.
"""

from __future__ import annotations

import base64
import json
import os
import subprocess
import uuid
from typing import Any

import httpx
from pytest_bdd import given, then, when

from config.settings import get_settings
from src.api.services import AuthService, BaseService
from src.api.services.recommendation_service import RecommendationService
from src.utils import data as fake
from tests.e2e.flows import recommendation_flow as recs
from tests.e2e.support import pear_edge_support as pe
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


# ── auth ───────────────────────────────────────────────────────────────────








# ── deploy-runtime: identity boot guard ────────────────────────────────────
def _identity_image() -> str:
    """The image agora builds for identity (`agora-identity:local` is a stale image from the
    retired full_team_repo and proves nothing); override with IDENTITY_IMAGE."""
    return os.getenv("IDENTITY_IMAGE", "agora-identity:local")


@when(
    "the identity image is started with ENV=production and the development signing key "
    "from the local compose file"
)
def start_identity_in_production(world: World) -> None:
    env = pe.compose_env("identity")
    assert "JWT_PRIVATE_KEY" in env and env.get("JWT_KID"), "compose has no dev signing key env"
    env["ENV"] = "production"
    name = f"e2e-identity-boot-guard-{uuid.uuid4().hex[:8]}"
    world.add_cleanup(
        lambda: subprocess.run(["docker", "rm", "-f", name], capture_output=True, timeout=30)
    )
    cmd = ["docker", "run", "--rm", "--name", name, "--network", SETTINGS.stack_network]
    cmd += [arg for k, v in env.items() for arg in ("-e", f"{k}={v}")]
    cmd.append(_identity_image())
    result = subprocess.run(cmd, capture_output=True, text=True, timeout=60)
    _extra(world)["boot"] = result


@then("the process exits non-zero and its log names the signing key")
def boot_refused(world: World) -> None:
    result: subprocess.CompletedProcess[str] = _extra(world)["boot"]
    log = result.stdout + result.stderr
    assert result.returncode != 0, f"identity booted in production with the dev key:\n{log}"
    assert "refusing to start" in log and ("JWT_KID" in log or "JWT_PRIVATE_KEY" in log), log
