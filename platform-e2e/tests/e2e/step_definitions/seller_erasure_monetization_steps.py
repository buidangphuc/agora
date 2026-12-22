"""Steps for promotion/seller_erasure_monetization.feature (change promotion-seller-erasure-monetization).

A `UserErased` envelope is produced to the real `identity.events` topic and the team-promotion erasure
group is awaited; the plan is observed through GetMySubscription, GetEntitlements and the wallet ledger,
the campaign through ListSponsoredSlots, RecordAdClick and ListMyAdCampaigns. The only database write
moves the old period end into the past so the stack's own renewal sweep sees the row as due.
"""

from __future__ import annotations

from pytest_bdd import when

from tests.e2e.step_definitions.ad_campaign_management_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.seller_fee_charge_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.seller_plan_billing_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.sponsored_ads_steps import _x
from tests.e2e.support import erasure_events_support as ev
from tests.e2e.support.tii_support import jwt_subject
from tests.e2e.support.world import World


def _erase(user_id: str) -> None:
    ev.publish_user_erased(user_id, roles=("seller",))
    ev.wait_group_caught_up(ev.PROMOTION_GROUP)


@when("a UserErased event for the ads seller is consumed")
def erase_ads_seller(world: World) -> None:
    _erase(jwt_subject(_x(world)["ad_seller"]))
