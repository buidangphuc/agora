from pytest_bdd import scenarios

from tests.e2e.step_definitions.eval_ops_steps import *  # noqa: F403

scenarios("eval/eval_runs.feature")
scenarios("eval/eval_ops.feature")
scenarios("eval/eval_retention.feature")
scenarios("eval/eval_erasure.feature")
