from pytest_bdd import scenarios

from tests.e2e.step_definitions.eval_behaviour_steps import *  # noqa: F403

scenarios("eval/consent_sweep.feature")
