from pytest_bdd import scenarios

from tests.e2e.step_definitions.checkout_xu_ui_steps import *  # noqa: F401,F403

scenarios("frontend/checkout_xu_ui.feature")
