"""Binds ai/assistant_synthetic_tag.feature (change eval-inline-guard)."""

from pytest_bdd import parsers, scenarios, then, when

from tests.e2e.step_definitions.assistant_arms_steps import (
    direct_no_principal,
    direct_no_trace,
    direct_refused,
)
from tests.e2e.step_definitions.assistant_synthetic_tag_steps import *  # noqa: F401,F403

scenarios("../features/ai/assistant_synthetic_tag.feature")

when("ShoppingAssistant is called by direct gRPC with no forwarded principal")(direct_no_principal)
then(parsers.parse('the direct call is refused with "{code}"'))(direct_refused)
then("no trace is exported for the direct call")(direct_no_trace)
