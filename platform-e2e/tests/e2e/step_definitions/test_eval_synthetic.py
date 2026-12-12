from pytest_bdd import given, scenarios

from tests.e2e.step_definitions.eval_synthetic_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.llm_judge_steps import langfuse_bootstrapped, langfuse_stack_up

scenarios("../features/ai/eval_synthetic.feature")

given("the local Langfuse stack is up")(langfuse_stack_up)
given("Langfuse is bootstrapped")(langfuse_bootstrapped)
