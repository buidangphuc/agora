from pytest_bdd import scenarios

from tests.e2e.step_definitions.eval_judges_steps import *  # noqa: F403

scenarios("eval/label_writeback.feature")
