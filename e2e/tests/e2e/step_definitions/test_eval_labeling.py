from pytest_bdd import scenarios

from tests.e2e.step_definitions.eval_blinding_steps import *  # noqa: F403

scenarios("eval/labeling_submit.feature")
