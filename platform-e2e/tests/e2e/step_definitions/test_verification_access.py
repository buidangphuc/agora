"""Binds services/verification_access.feature to its step definitions."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.common_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.verification_access_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.verification_kyc_audit_steps import *  # noqa: F403

scenarios("services/verification_access.feature")
