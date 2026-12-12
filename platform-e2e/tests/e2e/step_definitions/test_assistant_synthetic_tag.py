"""Binds ai/assistant_synthetic_tag.feature (change eval-inline-guard)."""

from pytest_bdd import scenarios, when

from tests.e2e.step_definitions.assistant_arms_steps import direct_no_principal
from tests.e2e.step_definitions.assistant_synthetic_tag_steps import *  # noqa: F401,F403

scenarios("../features/ai/assistant_synthetic_tag.feature")

when("ShoppingAssistant is called by direct gRPC with no forwarded principal")(direct_no_principal)
