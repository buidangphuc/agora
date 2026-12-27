"""Binds admin/staff_groups.feature (change staff-groups-voucher-team)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.staff_groups_steps import *  # noqa: F401,F403

scenarios("admin/staff_groups.feature")
