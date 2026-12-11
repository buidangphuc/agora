"""Binds ai/assistant_synthetic_tag.feature (change eval-inline-guard)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.assistant_arms_steps import direct_no_principal  # noqa: F401
from tests.e2e.step_definitions.assistant_synthetic_tag_steps import *  # noqa: F401,F403

scenarios("../features/ai/assistant_synthetic_tag.feature")
