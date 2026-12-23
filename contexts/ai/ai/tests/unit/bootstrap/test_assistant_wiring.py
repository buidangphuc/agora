from types import SimpleNamespace

from app.bootstrap.services import build_assistant_dependencies
from app.modules.business.ai_assistant.arms import ArmAssigner
from app.modules.business.ai_assistant.guard import AnswerGuard
from app.modules.business.ai_assistant.shopping import AssistantReply
from tests.factories import build_test_settings


async def test_llm_backend_wires_guard_arms_and_tracker_into_the_assistant():
    """Scenario: A price question is classified as price (guard, arm and trace reach the running service)."""
    settings = build_test_settings(
        ASSISTANT_BACKEND="llm_router",
        JUDGE_CHAT_MODEL="openai:guard-judge",
        RECS_FLIPT_URL="http://flipt:8080",
        LANGFUSE_USER_ID_HMAC_KEY="k",
        ASSISTANT_GUARD_CONFIG='{"price": {"mode": "flag", "safe_answer": ""}}',
    )
    deps = build_assistant_dependencies(settings)
    try:
        assert isinstance(deps.guard, AnswerGuard)
        assert isinstance(deps.arms, ArmAssigner)
        assert deps.tracker is not None
        assert deps.guard._config["price"].mode == "flag"
        assert deps.guard._config["cod"].mode == "hold"
    finally:
        await deps.aclose()


async def test_mock_backend_still_traces_and_has_no_judge():
    """Scenario: Flipt down runs control (no Flipt URL, no arm assigner)."""
    deps = build_assistant_dependencies(build_test_settings(ASSISTANT_BACKEND="mock"))
    try:
        assert deps.guard is None
        assert deps.arms is None
        assert deps.tracker is not None
    finally:
        await deps.aclose()


async def test_guard_disabled_by_settings_returns_the_reply_without_calling_the_judge():
    """Scenarios: Guard disabled bypasses the judge; returns the unguarded reply."""
    deps = build_assistant_dependencies(
        build_test_settings(
            ASSISTANT_BACKEND="llm_router",
            JUDGE_CHAT_MODEL="openai:guard-judge",
            ASSISTANT_GUARD_ENABLED=False,
        )
    )
    guard = deps.guard
    assert guard is not None
    judged = []

    class _Judge:
        async def ainvoke(self, messages, **kwargs):
            judged.append(messages)
            return SimpleNamespace(content='{"verdict":"fail","critique":"x"}')

    reply = AssistantReply("first reply", "llm_router")

    async def regenerate(critique):
        return AssistantReply("second reply", "llm_router")

    try:
        guard._judge = _Judge()
        outcome = await guard.hold(
            feature="price",
            question="giá bao nhiêu",
            reply=reply,
            cards=[],
            regenerate=regenerate,
        )
    finally:
        await deps.aclose()

    assert judged == []
    assert outcome.reply is reply
    assert outcome.verdict == "none"
