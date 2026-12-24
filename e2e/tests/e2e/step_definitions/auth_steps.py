"""Authentication steps — driven through the real UI login form."""

from __future__ import annotations

from pytest_bdd import given, then, when

from src.constants import PageName, timeouts
from src.pages import LoginPage
from tests.e2e.flows import scenario_buyer
from tests.e2e.support.world import World


@given("the login page is open")
def login_page_open(world: World) -> None:
    world.navigate_to(PageName.LOGIN)


@when("the user logs in as the seeded buyer")
def login_seeded_buyer(world: World) -> None:
    buyer = scenario_buyer(world)
    page: LoginPage = world.get_page(PageName.LOGIN)  # type: ignore[assignment]
    page.login(buyer.username, buyer.password)




@then("the user lands on the home page")
def landed_on_home(world: World) -> None:
    world.page.wait_for_url(f"{world.settings.base_url}/", timeout=timeouts.NAVIGATION)


