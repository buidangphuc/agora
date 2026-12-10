from pytest_bdd import scenarios

from tests.e2e.step_definitions.eval_controls_steps import *  # noqa: F403

scenarios("eval/labeling_controls.feature")
scenarios("eval/labeling_reliability.feature")
