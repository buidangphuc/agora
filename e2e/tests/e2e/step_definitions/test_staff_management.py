"""Binds admin/staff_management.feature (change staff-management)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.staff_groups_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.staff_management_steps import *  # noqa: F401,F403

scenarios("admin/staff_management.feature")
