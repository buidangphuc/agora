"""Seller side of the sponsored campaign steps (change promotion-ads-campaign-mgmt).

Black box through the gateway (Connect JSON); campaign state is read through ListMyAdCampaigns.
"""

from __future__ import annotations

from pytest_bdd import parsers, then

from tests.e2e.step_definitions.sponsored_ads_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.sponsored_ads_steps import _call, _my_campaign, _x
from tests.e2e.support.world import World


def _manage(world: World, token: str, method: str) -> None:
    _x(world)["mgmt_resp"] = _call(token, method, {"campaignId": _x(world)["ad_campaign"]})


@then(parsers.parse('the seller\'s listed campaign reads status "{status}" and spent {spent:d}'))
def listed(world: World, status: str, spent: int) -> None:
    campaign = _my_campaign(world)
    assert campaign.get("status") == status, campaign
    assert int(campaign.get("spent", 0)) == spent, campaign
