"""Steps for analytics/ga4_relay_claim.feature (change engagement-side-integrity).

Builds on ga4_purchase_relay_steps (mock, relay container, order producer). The only new steps are
the dead-letter redrive and the UserErased event for the relay's erasure consumer.
"""

from __future__ import annotations

import os

from pytest_bdd import parsers, when

from tests.e2e.step_definitions.ga4_purchase_relay_steps import _n
from tests.e2e.support import erasure_events_support as ev
from tests.e2e.support import ga4_relay_support as ga
from tests.e2e.support import plp_stack as stack
from tests.e2e.support.world import World


def _erasure_group() -> str:
    return os.getenv("GA4_RELAY_ERASURE_CONSUMER_GROUP", "team-analytics.ga4-relay-erasure")


@when(parsers.parse('the relay DLQ record of order "{order}" is redriven to order.events'))
def redrive_dlq_record(world: World, order: str) -> None:
    oid = _n(world, order)
    records = ga.dlq_records(oid)
    assert records, f"order {order} is not on {ga.dlq_topic()}"
    ga.produce(ga.get_settings().kafka_order_topic, oid, records[0])


@when(parsers.parse('a UserErased event for buyer "{buyer}" is consumed by the relay'))
def erase_buyer_in_relay(world: World, buyer: str) -> None:
    ev.publish_user_erased(_n(world, buyer))
    stack.wait_group_caught_up(_erasure_group(), timeout=ev.CONSUME_WAIT_S)
