"""Binds admin/review_moderation.feature (change admin-review-moderation)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.common_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.review_moderation_steps import *  # noqa: F401,F403

scenarios("admin/review_moderation.feature")
