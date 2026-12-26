"""Binds ops/llm_judge.feature (add-langfuse-llm-observability / llm-judge-evaluation)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.llm_judge_steps import *  # noqa: F401,F403

scenarios("ops/llm_judge.feature")
