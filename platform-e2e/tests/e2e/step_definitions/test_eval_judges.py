from pytest_bdd import scenarios

from tests.e2e.step_definitions.eval_judges_steps import *  # noqa: F403

scenarios("eval/judge_agreement.feature")
scenarios("eval/label_writeback.feature")
