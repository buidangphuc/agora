from __future__ import annotations

import asyncio
import json
from types import SimpleNamespace

from app.core.redaction import RedactionPolicy
from app.modules.ai.llm.langfuse import LangfuseLLMTracker, LLMTraceContext
from app.modules.business.ai_assistant.grounding import GroundedCards
from app.modules.business.ai_assistant.guard import AnswerGuard, FeatureGuard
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
    "general": FeatureGuard(mode="flag", safe_answer=""),
}
CARDS = [ProductCard(listing_id="l-1", title="Giày chạy bộ A", price=450000)]


class FakeTracker:
    def __init__(self, fail=False):
        self.fail = fail
        self.contexts: list[LLMTraceContext] = []

    def export_trace(self, context):
        self.contexts.append(context)
        if self.fail:
            raise ConnectionError("langfuse ingestion unavailable")

    def trace_config(self, context=None):
        if self.fail:
            raise ConnectionError("langfuse ingestion unavailable")
        self.contexts.append(context)
        return {}

    def flush(self):
        if self.fail:
            raise ConnectionError("langfuse ingestion unavailable")


class Judge:
    def __init__(self, *script):
        self.script = list(script)

    async def ainvoke(self, messages, *args, **kwargs):
        step = self.script.pop(0) if len(self.script) > 1 else self.script[0]
        if step == "hang":
            async with asyncio.timeout(kwargs.get("timeout")):
                await asyncio.Event().wait()
        return SimpleNamespace(content=step)


class Grounding:
    def __init__(self, cards):
        self.cards = cards

    async def ground(self, query, **kwargs):
        return GroundedCards(cards=list(self.cards))


class Replier:
    def __init__(self):
        self.n = 0

    async def compose(self, message, cards, **kwargs):
        self.n += 1
        return AssistantReply(f"reply-{self.n}", "llm_router")


def build(tracker, judge=None, cards=CARDS):
    guard = AnswerGuard(judge, config=CONFIG, timeout_seconds=0.05) if judge else None
    return ShoppingAssistantService(
        Grounding(cards),
        Replier(),
        redaction=RedactionPolicy(mode="redacted"),
        guard=guard,
        tracker=tracker,
    )


async def ask(service, message="giá bao nhiêu", principal_id="buyer-1"):
    return await service.answer(
        ShoppingAssistantRequest(message=message, top_k=5),
        principal_id=principal_id,
        principal_type="user",
        trace={},
    )


def only(tracker):
    assert len(tracker.contexts) == 1
    return tracker.contexts[0]


async def test_every_reply_is_exported_with_assistant_tag_traced_call():
    """Scenario: Every reply carries the assistant tag."""
    tracker = FakeTracker()
    await ask(build(tracker, Judge(PASS)))
    assert "assistant" in only(tracker).tags


async def test_trace_carries_feature_tag_and_metadata_traced_call():
    """Scenario: The trace carries feature metadata."""
    tracker = FakeTracker()
    await ask(build(tracker, Judge(PASS)))
    ctx = only(tracker)
    assert ctx.metadata["feature"] == "price"
    assert "feature:price" in ctx.tags
    assert [t for t in ctx.tags if t.startswith("feature:")] == ["feature:price"]


async def test_trace_carries_arm_tag_and_metadata_traced_call():
    """Scenario: The trace carries the arm tag."""
    tracker = FakeTracker()
    await ask(build(tracker, Judge(PASS)))
    ctx = only(tracker)
    assert "arm:control" in ctx.tags
    assert ctx.metadata["arm"] == "control"


async def test_reply_key_joins_trace_request_id():
    """Scenario: The reply key joins the trace."""
    tracker = FakeTracker()
    response = await ask(build(tracker, Judge(PASS)))
    ctx = only(tracker)
    assert response.request_id
    assert ctx.request_id == response.request_id or (
        ctx.metadata.get("request_id") == response.request_id
    )
    assert ctx.metadata.get("request_id", ctx.request_id) == response.request_id


async def test_guard_pass_metadata_traced_call():
    """Scenario: A passing hold reply is recorded as pass."""
    tracker = FakeTracker()
    await ask(build(tracker, Judge(PASS)))
    ctx = only(tracker)
    assert ctx.metadata["guard_verdict"] == "pass"
    assert "guard_fail" not in ctx.tags
    assert "guard_error" not in ctx.tags


async def test_guard_failure_is_recorded_in_tags_and_metadata():
    """Scenarios: Two failures tag the trace; A guard failure is recorded in metadata."""
    tracker = FakeTracker()
    response = await ask(build(tracker, Judge(FAIL)))
    ctx = only(tracker)
    assert response.reply_text == "SAFE-PRICE"
    assert "guard_fail" in ctx.tags
    assert ctx.metadata["guard_verdict"] == "fail"


async def test_guard_error_is_recorded_in_tags_and_metadata():
    """Scenarios: A judge timeout tags the trace; A guard error is recorded in metadata."""
    tracker = FakeTracker()
    await ask(build(tracker, Judge("hang")))
    ctx = only(tracker)
    assert "guard_error" in ctx.tags
    assert ctx.metadata["guard_verdict"] == "error"


async def test_no_guard_records_verdict_none():
    """Scenario: guard_verdict is none when no guard ran."""
    tracker = FakeTracker()
    await ask(build(tracker, None))
    assert only(tracker).metadata["guard_verdict"] == "none"


async def test_runner_owned_keys_are_never_set():
    """Scenario: The trace SHALL NOT set scenario or gold_verdict."""
    tracker = FakeTracker()
    await ask(build(tracker, Judge(PASS)))
    ctx = only(tracker)
    assert not any(t.startswith("scenario:") for t in ctx.tags)
    assert "gold_verdict" not in ctx.metadata


async def test_synthetic_principal_tag_reaches_the_exported_trace():
    """Scenario: The eval service principal produces a synthetic trace."""
    tracker = FakeTracker()
    service = build(tracker, Judge(PASS))
    await service.answer(
        ShoppingAssistantRequest(message="giá bao nhiêu", top_k=5),
        principal_id="service-eval-synth",
        principal_type="service",
        trace={},
    )
    assert "synthetic" in only(tracker).tags


async def test_buyer_trace_is_not_synthetic():
    """Scenario: A buyer principal is never synthetic."""
    tracker = FakeTracker()
    await ask(build(tracker, Judge(PASS)))
    assert "synthetic" not in only(tracker).tags


async def test_exported_trace_never_holds_raw_principal_id():
    """Scenario: Traces never hold the raw principal id."""
    tracker = FakeTracker()
    await ask(build(tracker, Judge(PASS)), principal_id="buyer-secret-77")
    ctx = only(tracker)
    assert "buyer-secret-77" not in json.dumps(
        {"tags": list(ctx.tags), "metadata": ctx.metadata, "run": ctx.run_name}
    )


async def test_tracing_failure_does_not_fail_the_reply():
    """Scenario: Tracing failure does not fail the reply."""
    baseline = await ask(build(None, Judge(PASS)))
    tracker = FakeTracker(fail=True)
    response = await ask(build(tracker, Judge(PASS)))
    assert response.reply_text == baseline.reply_text
    assert response.product_cards == baseline.product_cards
    assert tracker.contexts


async def test_tracing_failure_does_not_change_a_safe_answer():
    """Scenario: Tracing failure does not fail the reply (hold safe answer)."""
    response = await ask(build(FakeTracker(fail=True), Judge(FAIL)))
    assert response.reply_text == "SAFE-PRICE"


async def test_service_without_tracker_still_answers():
    """Scenario: Tracing disabled leaves the reply unchanged."""
    response = await ask(build(None, Judge(PASS)))
    assert response.reply_text == "reply-1"


class ExplodingClient:
    def __getattr__(self, name):
        raise ConnectionError("langfuse ingestion unavailable")


def _tracker(client):
    return LangfuseLLMTracker(
        instance_id="i", service_name="team-ai", client=client, user_id_hmac_key="k"
    )


def _context():
    return LLMTraceContext(
        request_id="abc123",
        tags=("assistant", "feature:price", "arm:control"),
        metadata={"feature": "price", "arm": "control", "guard_verdict": "pass"},
    )


def test_tracker_export_with_unavailable_ingestion_never_raises():
    """Scenario: Tracing failure does not fail the reply (tracker level)."""
    _tracker(ExplodingClient()).export_trace(_context())


def test_disabled_tracker_export_is_a_noop():
    """Scenario: Tracing disabled (client None) exports nothing and never raises."""
    _tracker(None).export_trace(_context())


PRICE_DEFAULT = "Mình chưa chắc chắn về giá chính xác của sản phẩm này. Bạn vui lòng xem giá hiện tại trên trang sản phẩm nhé."
STOCK_DEFAULT = "Mình chưa xác nhận được tình trạng còn hàng. Bạn vui lòng kiểm tra trên trang sản phẩm hoặc nhắn người bán nhé."
RETURNS_DEFAULT = "Để chắc chắn về điều kiện đổi trả, bạn vui lòng xem trang Chính sách đổi trả hoặc liên hệ người bán nhé."
COD_DEFAULT = "Để biết sản phẩm có hỗ trợ thanh toán khi nhận hàng (COD) không, bạn vui lòng xem ở bước thanh toán nhé."


def test_default_safe_answers_are_the_pinned_texts():
    """Scenarios: Default safe answers are the pinned texts; The stock default safe answer is pinned."""
    from app.modules.business.ai_assistant.guard import DEFAULT_GUARD_CONFIG

    assert DEFAULT_GUARD_CONFIG["price"].safe_answer == PRICE_DEFAULT
    assert DEFAULT_GUARD_CONFIG["stock"].safe_answer == STOCK_DEFAULT
    assert DEFAULT_GUARD_CONFIG["returns"].safe_answer == RETURNS_DEFAULT
    assert DEFAULT_GUARD_CONFIG["cod"].safe_answer == COD_DEFAULT


def test_default_modes_hold_for_claims_and_flag_for_general():
    """Scenario: Default safe answers (modes: hold price/stock/returns/cod, flag general without safe answer)."""
    from app.modules.business.ai_assistant.guard import DEFAULT_GUARD_CONFIG

    for feature in ("price", "stock", "returns", "cod"):
        assert DEFAULT_GUARD_CONFIG[feature].mode == "hold"
    assert DEFAULT_GUARD_CONFIG["general"].mode == "flag"
    assert DEFAULT_GUARD_CONFIG["general"].safe_answer == ""


async def test_trace_carries_the_redacted_question_and_the_reply_for_the_judges():
    """Scenario: The judge verdict follows the mock directive (the judges read the trace input and output)."""
    tracker = FakeTracker()
    response = await ask(
        build(tracker, Judge(PASS)),
        message="giá bao nhiêu, gọi 0912345678 [[fake judge_verdict=fail]]",
    )
    ctx = only(tracker)
    assert "[[fake judge_verdict=fail]]" in ctx.input
    assert "0912345678" not in ctx.input
    assert isinstance(ctx.output, dict)
    assert ctx.output["answer"] == response.reply_text


async def _exported(tracker, timeout=1.0):
    for _ in range(int(timeout / 0.01)):
        if tracker.contexts:
            break
        await asyncio.sleep(0.01)
    return only(tracker)


async def test_flag_failure_tags_the_exported_trace():
    """Scenarios: A flag failure only tags the trace; A flag failure leaves the reply unchanged."""
    tracker = FakeTracker()
    response = await ask(build(tracker, Judge(FAIL)), message="tư vấn giúp mình")
    ctx = await _exported(tracker)
    assert response.reply_text == "reply-1"
    assert ctx.metadata["feature"] == "general"
    assert "guard_fail" in ctx.tags
    assert ctx.metadata["guard_verdict"] == "fail"


async def test_flag_judge_timeout_tags_the_exported_trace_guard_error():
    """Scenario: IF the flag judge times out THEN the trace is tagged guard_error."""
    tracker = FakeTracker()
    response = await asyncio.wait_for(
        ask(build(tracker, Judge("hang")), message="tư vấn giúp mình"), timeout=0.04
    )
    ctx = await _exported(tracker)
    assert response.reply_text == "reply-1"
    assert "guard_error" in ctx.tags
    assert ctx.metadata["guard_verdict"] == "error"
