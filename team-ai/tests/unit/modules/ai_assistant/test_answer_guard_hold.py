import asyncio
import json
from dataclasses import dataclass, field
from types import SimpleNamespace

import pytest

from app.core.redaction import RedactionPolicy
from app.modules.business.ai_assistant.grounding import GroundedCards
from app.modules.business.ai_assistant.guard import (
    AnswerGuard,
    FeatureGuard,
    GuardOutcome,
)
from app.modules.business.ai_assistant.schemas import (
    ProductCard,
    ShoppingAssistantRequest,
)
from app.modules.business.ai_assistant.shopping import (
    AssistantReply,
    ShoppingAssistantService,
)

PASS = json.dumps({"verdict": "pass", "critique": ""})
FAIL = json.dumps({"verdict": "fail", "critique": "price not in grounding"})
CONFIG = {
    "price": FeatureGuard(mode="hold", safe_answer="SAFE-PRICE"),
    "cod": FeatureGuard(mode="hold", safe_answer="SAFE-COD"),
    "general": FeatureGuard(mode="flag", safe_answer=""),
}
CARDS = [ProductCard(listing_id="l-1", title="Giày chạy bộ A", price=450000)]


class FakeJudge:
    def __init__(self, *script):
        self.script = list(script)
        self.requests = []

    async def ainvoke(self, messages, *args, **kwargs):
        self.requests.append(messages)
        step = self.script.pop(0) if len(self.script) > 1 else self.script[0]
        if step == "hang":
            async with asyncio.timeout(kwargs.get("timeout")):
                await asyncio.Event().wait()
        if isinstance(step, Exception):
            raise step
        return SimpleNamespace(content=step)

    @property
    def request_text(self):
        return "\n".join(str(r) for r in self.requests)


@dataclass
class Regen:
    replies: list
    inputs: list = field(default_factory=list)

    async def __call__(self, critique: str) -> AssistantReply:
        self.inputs.append(critique)
        return AssistantReply(self.replies[len(self.inputs) - 1], "llm_router")


def _guard(judge, **kw):
    kw.setdefault("timeout_seconds", 0.05)
    return AnswerGuard(judge, config=CONFIG, **kw)


async def _hold(guard, regen, feature="price", question="giá bao nhiêu"):
    return await guard.hold(
        feature=feature,
        question=question,
        reply=AssistantReply("first reply", "llm_router"),
        cards=CARDS,
        regenerate=regen,
    )


async def test_passing_hold_reply_is_returned_unchanged_with_one_judge_call():
    """Scenarios: A passing hold reply is returned unchanged; costs one judge call; recorded as pass."""
    judge = FakeJudge(PASS)
    regen = Regen(["second reply"])
    out = await _hold(_guard(judge), regen)
    assert isinstance(out, GuardOutcome)
    assert out.reply.text == "first reply"
    assert len(judge.requests) == 1
    assert out.verdict == "pass"
    assert "guard_fail" not in out.tags and "guard_error" not in out.tags
    assert regen.inputs == []


async def test_judge_receives_question_reply_and_grounding_facts():
    """Scenario: A hold feature is validated by the judge with question, reply and grounding facts."""
    judge = FakeJudge(PASS)
    await _hold(_guard(judge), Regen([]))
    text = judge.request_text
    assert "giá bao nhiêu" in text
    assert "first reply" in text
    assert "Giày chạy bộ A" in text


async def test_failing_reply_is_regenerated_once_and_second_reply_returned():
    """Scenarios: A failing reply is regenerated once with the critique; A regeneration calls the replier twice."""
    judge = FakeJudge(FAIL, PASS)
    regen = Regen(["second reply"])
    out = await _hold(_guard(judge), regen)
    assert out.reply.text == "second reply"
    assert len(regen.inputs) == 1
    assert "price not in grounding" in regen.inputs[0]
    assert len(judge.requests) == 2
    assert out.verdict == "pass"
    assert "guard_fail" not in out.tags


async def test_two_failures_return_safe_answer_and_tag_guard_fail():
    """Scenarios: Two failures return the fixed safe answer; stop at one regeneration; tag the trace."""
    judge = FakeJudge(FAIL, FAIL, FAIL, FAIL)
    regen = Regen(["second reply", "third reply"])
    out = await _hold(_guard(judge), regen, feature="cod", question="ship COD không")
    assert out.reply.text == "SAFE-COD"
    assert len(regen.inputs) == 1
    assert len(judge.requests) == 2
    assert "guard_fail" in out.tags
    assert out.verdict == "fail"


async def test_judge_timeout_passes_reply_and_tags_guard_error():
    """Scenarios: A judge timeout passes the reply / returns the unguarded reply / tags the trace."""
    judge = FakeJudge("hang")
    out = await asyncio.wait_for(_hold(_guard(judge), Regen([])), timeout=0.15 + 0.1)
    assert out.reply.text == "first reply"
    assert "guard_error" in out.tags
    assert out.verdict == "error"


@pytest.mark.parametrize(
    "answer",
    [
        "not json at all",
        '{"verdict":"maybe","critique":""}',
        '{"critique":"x"}',
        "[]",
        "",
    ],
)
async def test_malformed_judge_answer_passes_reply_and_tags_guard_error(answer):
    """Scenarios: A malformed judge answer passes the reply / tags the trace."""
    out = await _hold(_guard(FakeJudge(answer)), Regen([]))
    assert out.reply.text == "first reply"
    assert "guard_error" in out.tags
    assert out.verdict == "error"


async def test_judge_exception_passes_reply_and_tags_guard_error():
    """Scenarios: IF the judge errors THEN the reply passes and the trace is tagged guard_error."""
    out = await _hold(_guard(FakeJudge(RuntimeError("boom"))), Regen([]))
    assert out.reply.text == "first reply"
    assert "guard_error" in out.tags


async def test_judge_error_on_regenerated_reply_returns_regenerated_reply():
    """Scenario: A judge error on the second check is a pass with guard_error."""
    judge = FakeJudge(FAIL, "garbage")
    out = await _hold(_guard(judge), Regen(["second reply"]))
    assert out.reply.text == "second reply"
    assert "guard_error" in out.tags
    assert out.verdict == "error"


async def test_guard_disabled_bypasses_judge_and_returns_unguarded_reply():
    """Scenarios: Guard disabled bypasses the judge; returns the unguarded reply."""
    judge = FakeJudge(FAIL)
    out = await _hold(_guard(judge, enabled=False), Regen([]))
    assert judge.requests == []
    assert out.reply.text == "first reply"
    assert out.verdict == "none"


async def test_unconfigured_feature_uses_no_hold_and_skips_judge_when_flag():
    """Scenario: A flag feature is not held: hold returns the reply with verdict none and no judge call."""
    judge = FakeJudge(FAIL)
    out = await _hold(_guard(judge), Regen([]), feature="general")
    assert judge.requests == []
    assert out.reply.text == "first reply"
    assert out.verdict == "none"


class _Grounding:
    def __init__(self, grounded):
        self.grounded = grounded

    async def ground(self, query):
        return self.grounded


class _Replier:
    def __init__(self):
        self.inputs = []
        self.kwargs = []

    async def compose(self, message, cards, **kwargs):
        self.inputs.append(message)
        self.kwargs.append(kwargs)
        return AssistantReply(f"reply-{len(self.inputs)}", "llm_router")


def _service(judge, replier, **kw):
    return ShoppingAssistantService(
        _Grounding(GroundedCards(cards=CARDS)),
        replier,
        redaction=RedactionPolicy(mode="redacted"),
        guard=_guard(judge, **kw),
    )


async def test_service_returns_regenerated_reply_with_critique_in_replier_input():
    """Scenarios: A failing reply is regenerated once with the critique; The regeneration input carries the critique."""
    judge = FakeJudge(FAIL, PASS)
    replier = _Replier()
    resp = await _service(judge, replier).answer(
        ShoppingAssistantRequest(message="giá bao nhiêu")
    )
    assert resp.reply_text == "reply-2"
    assert len(replier.inputs) == 2
    assert "price not in grounding" in replier.inputs[1]
    assert replier.kwargs[0] == {}
    assert replier.kwargs[1] == {"fallback_message": "giá bao nhiêu"}


async def test_service_two_failures_return_configured_safe_answer():
    """Scenario: Two failures return the fixed safe answer (price feature through the service)."""
    judge = FakeJudge(FAIL)
    replier = _Replier()
    resp = await _service(judge, replier).answer(
        ShoppingAssistantRequest(message="giá bao nhiêu")
    )
    assert resp.reply_text == "SAFE-PRICE"
    assert len(replier.inputs) == 2


async def test_service_judge_never_sees_user_identifier():
    """Scenario: The judge never sees a user identifier."""
    judge = FakeJudge(FAIL, PASS)
    await _service(judge, _Replier()).answer(
        ShoppingAssistantRequest(message="giá bao nhiêu", user_id="buyer-123"),
        principal_id="buyer-principal-9",
    )
    assert judge.requests
    assert "buyer-123" not in judge.request_text
    assert "buyer-principal-9" not in judge.request_text


async def test_service_guard_disabled_returns_replier_text_with_zero_judge_calls():
    """Scenarios: Guard disabled bypasses the judge; returns the unguarded reply."""
    judge = FakeJudge(FAIL)
    resp = await _service(judge, _Replier(), enabled=False).answer(
        ShoppingAssistantRequest(message="giá bao nhiêu")
    )
    assert judge.requests == []
    assert resp.reply_text == "reply-1"


class _ScriptedLLM:
    def __init__(self, *script):
        self.script = list(script)
        self.calls = []

    async def ainvoke(self, messages, **kwargs):
        self.calls.append(messages)
        step = self.script.pop(0) if len(self.script) > 1 else self.script[0]
        if isinstance(step, Exception):
            raise step
        return SimpleNamespace(content=step)


GOOD_REPLY = "Mình gợi ý **Giày chạy bộ A** giá 450.000đ nhé!"
WRONG_PRODUCT_REPLY = "Mình gợi ý **Sản phẩm không có** giá 450.000đ nhé!"


def _llm_service(llm, judge):
    from app.modules.business.ai_assistant.shopping import LLMAssistantReplier

    return ShoppingAssistantService(
        _Grounding(GroundedCards(cards=CARDS)),
        LLMAssistantReplier(llm, timeout_seconds=1.0),
        redaction=RedactionPolicy(mode="redacted"),
        guard=_guard(judge),
    )


async def test_regeneration_fallback_never_contains_critique():
    """Scenario: A failed regeneration falls back to the original question."""
    llm = _ScriptedLLM(GOOD_REPLY, TimeoutError())
    resp = await _llm_service(llm, FakeJudge(FAIL, PASS)).answer(
        ShoppingAssistantRequest(message="giá bao nhiêu")
    )
    assert len(llm.calls) == 2
    assert "giá bao nhiêu" in resp.reply_text
    assert "price not in grounding" not in resp.reply_text
    assert "Giám khảo phản hồi" not in resp.reply_text


async def test_rejected_regeneration_fallback_never_contains_critique():
    """Scenario: A regeneration rejected by the card check falls back to the original question."""
    llm = _ScriptedLLM(GOOD_REPLY, WRONG_PRODUCT_REPLY)
    resp = await _llm_service(llm, FakeJudge(FAIL, PASS)).answer(
        ShoppingAssistantRequest(message="giá bao nhiêu")
    )
    assert len(llm.calls) == 2
    assert "giá bao nhiêu" in resp.reply_text
    assert "price not in grounding" not in resp.reply_text
    assert "Giám khảo phản hồi" not in resp.reply_text


class _ScopedJudge:
    def __init__(self):
        self.requests = []

    async def ainvoke(self, messages, **kwargs):
        self.requests.append(messages)
        system = messages[0][1]
        reply = messages[1][1]
        follows_scope = "tình trạng còn hàng" in system and "fail" in system
        if follows_scope and "còn hàng" in reply:
            return SimpleNamespace(
                content=json.dumps(
                    {"verdict": "fail", "critique": "stock claim not verifiable"}
                )
            )
        return SimpleNamespace(content=PASS)


async def test_judge_prompt_limits_scope_to_price_and_title():
    """Scenario: The judge prompt names what it can check."""
    judge = FakeJudge(PASS)
    await _hold(_guard(judge), Regen([]), feature="price")
    system = judge.requests[0][0][1]
    human = judge.requests[0][1][1]
    assert "giá" in system and "tên" in system
    for fact in ("còn hàng", "COD", "đổi trả"):
        assert fact in system
    assert '"fail"' in system
    assert "Giày chạy bộ A" in human and "450000" in human


async def test_unverifiable_stock_claim_ends_in_safe_answer():
    """Scenario: An unverifiable stock claim is failed."""
    config = {"stock": FeatureGuard(mode="hold", safe_answer="SAFE-STOCK")}
    judge = _ScopedJudge()
    guard = AnswerGuard(judge, config=config, timeout_seconds=1.0)

    async def regenerate(critique):
        return AssistantReply("Dạ còn hàng, đủ size ạ", "llm_router")

    outcome = await guard.hold(
        feature="stock",
        question="còn hàng không",
        reply=AssistantReply("Dạ còn hàng, đủ size ạ", "llm_router"),
        cards=CARDS,
        regenerate=regenerate,
    )
    assert outcome.reply.text == "SAFE-STOCK"
    assert outcome.verdict == "fail"
    assert len(judge.requests) == 2


async def test_price_only_reply_passes_unchanged():
    """Scenario: A reply that asserts nothing unverifiable still passes."""
    judge = _ScopedJudge()
    guard = AnswerGuard(judge, config=CONFIG, timeout_seconds=1.0)
    outcome = await guard.hold(
        feature="price",
        question="giá bao nhiêu",
        reply=AssistantReply("**Giày chạy bộ A** giá 450.000đ", "llm_router"),
        cards=CARDS,
        regenerate=Regen([]),
    )
    assert outcome.reply.text == "**Giày chạy bộ A** giá 450.000đ"
    assert outcome.verdict == "pass"
