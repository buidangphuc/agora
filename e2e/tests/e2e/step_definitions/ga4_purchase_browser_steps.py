"""Purchase beacon of the browser (add-ga4-purchase-relay).

Black box: the /api/track beacon bodies captured by ga4_datalayer_steps.
"""

from __future__ import annotations

from pytest_bdd import then, when

from tests.e2e.step_definitions.ga4_datalayer_steps import _start_recording
from tests.e2e.support.world import World


@when("the buyer starts recording tracking beacons")
def start_recording(world: World) -> None:
    _start_recording(world)


def _purchase_beacons(world: World) -> list[dict]:
    return [
        b
        for batch in world.state.extra["track_batches"]
        for b in batch
        if str(b.get("type", "")).lower() == "purchase"
    ]


@then("the /api/track requests carry exactly 1 purchase beacon with the id of the created order")
def beacon_purchase(world: World) -> None:
    beacons = _purchase_beacons(world)
    assert len(beacons) == 1, f"purchase beacons: {beacons}"
    tx = beacons[0].get("transactionId") or beacons[0].get("transaction_id")
    assert tx == world.state.order_id, beacons[0]
