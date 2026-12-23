"""Steps for analytics/ga4_relay_claim.feature (change engagement-side-integrity).

The buyers of ga4_purchase_relay_steps are handed to the account deletion steps, which delete the
account through the gateway and let the identity sweeper publish the real UserErased.
"""

from __future__ import annotations

from pytest_bdd import given, parsers, then

from config.settings import get_settings
from tests.e2e.step_definitions.ga4_purchase_relay_steps import _client_ids, _oic
from tests.e2e.support import ga4_relay_support as ga
from tests.e2e.support.world import World


@given(parsers.parse('"{name}" is signed in with no obligations'))
def signed_in(world: World, name: str) -> None:
    actor = _oic(world).actors[name]
    world.state.extra.setdefault("users", {})[name] = {
        "id": actor.user_id,
        "username": actor.username,
        "password": get_settings().seed_password,
        "token": actor.token,
    }


@then(
    parsers.parse(
        'the relay holds no GA client id of buyer "{erased}" and still holds the one of buyer "{kept}"'
    )
)
def mapping_deleted(world: World, erased: str, kept: str) -> None:
    actors = _oic(world).actors
    ga.wait_client_ids(
        [actors[erased].user_id, actors[kept].user_id],
        {actors[kept].user_id: _client_ids(world)[kept]},
    )
