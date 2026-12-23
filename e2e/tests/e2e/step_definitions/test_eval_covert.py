from pytest_bdd import scenarios

from tests.e2e.step_definitions.eval_covert_steps import *  # noqa: F403

scenarios("eval/review_items.feature")
scenarios("eval/buyer_feedback.feature")
