"""Steps for the frontend-legal-pages features (legal_pages, legal_signup). Black box: HTTP and the
browser for the shell, the gateway for the ledger (PrivacyService.ListMyConsents).
"""

from __future__ import annotations

from pytest_bdd import parsers, then, when

from config.settings import get_settings
from src.constants import PageName
from src.constants import legal_versions as legal
from src.pages import RegisterPage
from src.utils import data as fake
from tests.e2e.step_definitions.legal_consent_steps import PRIVACY, TERMS, _all_records
from tests.e2e.support import legal_ui_support as lu
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

ANALYTICS = "CONSENT_PURPOSE_ANALYTICS"
MARKETING = "CONSENT_PURPOSE_MARKETING"


def _x(world: World) -> dict:
    return world.state.extra.setdefault("legal_ui", {})


def _base(world: World) -> str:
    return world.settings.base_url


# ── legal pages ──────────────────────────────────────────────────────────────
@when("an anonymous visitor requests each of the seven legal slugs")
def request_all(world: World) -> None:
    _x(world)["resps"] = {s: lu.get(_base(world), "/" + s) for s in lu.SLUGS}


@then("each response is 200")
def each_200(world: World) -> None:
    bad = {s: r.status_code for s, r in _x(world)["resps"].items() if r.status_code != 200}
    assert not bad, bad


# ── sign-up ──────────────────────────────────────────────────────────────────
@when("the visitor submits the register form with both boxes checked")
def submit_both(world: World) -> None:
    username = fake.unique_username("legal_ui")
    _x(world)["username"] = username
    page: RegisterPage = world.get_page(PageName.REGISTER)  # type: ignore[assignment]
    page.register(username, get_settings().seed_password, "buyer")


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
