"""Binds frontend/admin_eval_labeling_ui.feature (change eval-admin-labeling-ui, initiative llm-eval-platform)."""

from pytest_bdd import scenarios, when

from tests.e2e.step_definitions.admin_eval_labeling_ui_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.common_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.common_steps import logged_in_as_admin_api

scenarios("frontend/admin_eval_labeling_ui.feature")

when("an admin is logged in")(logged_in_as_admin_api)
