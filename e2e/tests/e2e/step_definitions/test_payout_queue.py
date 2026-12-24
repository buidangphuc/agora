"""Binds admin/payout_queue.feature (change admin-payout-queue)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.common_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.payout_queue_steps import *  # noqa: F401,F403

scenarios("admin/payout_queue.feature")
