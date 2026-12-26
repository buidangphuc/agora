"""Binds domain/seller_erasure.feature (change domain-seller-erasure, initiative trust-legal).

The seller requests the account deletion through the gateway; every effect is read back there.
"""

from __future__ import annotations

from pytest_bdd import given, parsers, scenarios, then, when

from config.settings import get_settings
from tests.e2e.support import account_deletion_support as ad
from tests.e2e.support import seller_erasure_support as se
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

scenarios("domain/seller_erasure.feature")

INDEX_S = 90.0
EFFECT_S = 60.0


def _x(world: World) -> dict:
    return world.state.extra.setdefault("sel", {"sellers": {}, "listings": {}})


def _seller(world: World, name: str) -> dict:
    return _x(world)["sellers"][name]


def _listing(world: World, label: str) -> tuple[str, str]:
    return _x(world)["listings"][label]


@given(parsers.parse('an erasure seller "{name}" with a published listing "{label}"'))
def seller_listing(world: World, name: str, label: str) -> None:
    seller = se.new_seller(f"sel_{name.lower()}")
    _x(world)["sellers"][name] = seller
    _x(world)["listings"][label] = se.create_listing(seller)


@given(parsers.parse('the listing "{label}" is findable in search'))
@then(parsers.parse('the listing "{label}" is findable in search'))
def listing_is_findable(world: World, label: str) -> None:
    lid, title = _listing(world, label)
    s.eventually(lambda: lid in se.search_hits(title), "listing in search", timeout_s=INDEX_S)


@when(
    parsers.parse(
        'the erasure seller "{name}" requests the account deletion and the cancel window passes'
    )
)
def delete_account(world: World, name: str) -> None:
    settings = get_settings()
    wait_s = settings.account_deletion_window_s + settings.account_erasure_sweep_s
    assert wait_s <= settings.max_wait_s, (
        "ACCOUNT_DELETION_CANCEL_WINDOW and ACCOUNT_ERASURE_SWEEP_INTERVAL add up to "
        f"{wait_s:.0f}s, longer than PLP_MAX_WAIT_S={settings.max_wait_s:.0f}s: this scenario needs "
        "an environment with a short window"
    )
    seller = _seller(world, name)
    resp = ad.request_deletion(seller["token"], seller["password"])
    assert resp.status_code == 200, f"RequestAccountDeletion {resp.status_code}: {resp.text[:300]}"
    lid, _ = _listing(world, "P1")
    s.eventually(
        lambda: se.get_listing(lid).status_code == 404,
        "the listing of the deleted account to be gone",
        wait_s + EFFECT_S,
    )


@then(parsers.parse('within {sec:d} seconds a search for the title of "{label}" returns 0 results'))
def then_not_searchable(world: World, sec: int, label: str) -> None:
    _, title = _listing(world, label)
    s.eventually(lambda: se.search_hits(title) == [], "listing gone from search", float(sec))


@then(parsers.parse('GetListing for "{label}" returns not_found'))
def then_get_not_found(world: World, label: str) -> None:
    resp = se.get_listing(_listing(world, label)[0])
    assert (resp.status_code, resp.json().get("code")) == (404, "not_found"), resp.text


@then(parsers.parse('the erasure seller "{name}" cannot create a listing with the old token'))
def then_cannot_create(world: World, name: str) -> None:
    resp = se.post_listing(_seller(world, name), se.payload("Created after the erasure"))
    # The gateway refuses the revoked session, listing refuses the erased seller.
    assert ad.code(resp) in ("unauthenticated", "permission_denied"), resp.text
