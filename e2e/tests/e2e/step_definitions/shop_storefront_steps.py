from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import then

from src.constants import timeouts
from tests.e2e.support.world import World


@then("the buyer can toggle following the shop")
def buyer_toggles_following_shop(world: World) -> None:
    follow_btn = world.page.get_by_role("button", name="Theo Dõi")
    follow_btn.click()
    expect(world.page.get_by_role("button", name="Đang Theo Dõi")).to_be_visible(
        timeout=timeouts.DEFAULT
    )
