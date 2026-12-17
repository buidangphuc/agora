"""Binds ai/llm_judge.feature (add-langfuse-llm-observability / llm-judge-evaluation, destructive, -m langfuse)."""

from pytest_bdd import scenarios

from tests.e2e.step_definitions.llm_judge_steps import *  # noqa: F401,F403

scenarios("ai/llm_judge.feature")
