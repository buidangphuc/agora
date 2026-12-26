"""Binds ops/eval_labeling.feature (change eval-admin-labeling-ui)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.admin_eval_labeling_ui_steps import *  # noqa: F401,F403

scenarios("ops/eval_labeling.feature")
