from pytest_bdd import scenarios

from tests.e2e.step_definitions.eval_synthetic_steps import *  # noqa: F401,F403

scenarios("../features/ai/eval_synthetic.feature")
