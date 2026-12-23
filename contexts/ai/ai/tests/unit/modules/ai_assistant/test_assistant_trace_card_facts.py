from __future__ import annotations

import asyncio
import json
from types import SimpleNamespace

from langfuse import Langfuse
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export.in_memory_span_exporter import InMemorySpanExporter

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
CARD_KEYS = {"listing_id", "title", "price", "currency", "image_url"}
CARDS = [
    ProductCard(
        listing_id="l-1",
        title="Giày chạy bộ A",
        price=450000,
        image_url="https://cdn.example/a.jpg",
        discount_rate=10,
        rating=4.5,
        rating_text="4.5/5 (12 đánh giá)",
    ),
    ProductCard(listing_id="l-2", title="Áo khoác B", price=320000),
]


class FakeTracker:
    def __init__(self):
        self.contexts: list[LLMTraceContext] = []

    def export_trace(self, context):
        self.contexts.append(context)


class Judge:
    def __init__(self):
        self.messages = []

    async def ainvoke(self, messages, *args, **kwargs):
        self.messages.append(messages)
        return SimpleNamespace(content=PASS)


class Grounding:
    def __init__(self, cards):
        self.cards = cards

    async def ground(self, query, **kwargs):
        return GroundedCards(cards=list(self.cards))


class Replier:
    async def compose(self, message, cards, **kwargs):
        return AssistantReply(f"Dạ, **{cards[0].title}** giá 450.000đ", "llm_router")


def service(tracker, *, mode=None, judge=None, cards=CARDS):
    guard = None
    if mode is not None:
        guard = AnswerGuard(
            judge or Judge(),
            config={"general": FeatureGuard(mode=mode, safe_answer="SAFE")},
            timeout_seconds=0.5,
        )
    return ShoppingAssistantService(
        Grounding(cards),
        Replier(),
        redaction=RedactionPolicy(mode="redacted"),
        guard=guard,
        tracker=tracker,
    )


async def ask(svc, message="tư vấn giúp mình"):
    return await svc.answer(
        ShoppingAssistantRequest(message=message, top_k=5),
        principal_id="buyer-1",
        principal_type="user",
        trace={},
    )


async def exported(tracker, timeout=1.0):
    for _ in range(int(timeout / 0.01)):
        if tracker.contexts:
            break
        await asyncio.sleep(0.01)
    assert len(tracker.contexts) == 1
    return tracker.contexts[0]


def expected_cards():
    return [
        {
            "listing_id": "l-1",
            "title": "Giày chạy bộ A",
            "price": 450000,
            "currency": "VND",
            "image_url": "https://cdn.example/a.jpg",
        },
        {
            "listing_id": "l-2",
            "title": "Áo khoác B",
            "price": 320000,
            "currency": "VND",
            "image_url": "",
        },
    ]


async def test_direct_export_carries_answer_and_card_facts_in_output():
    tracker = FakeTracker()
    response = await ask(service(tracker))
    ctx = await exported(tracker)
    assert isinstance(ctx.output, dict)
    assert ctx.output["answer"] == response.reply_text
    assert ctx.output["cards"] == expected_cards()


async def test_deferred_flag_export_carries_card_facts_in_output():
    tracker = FakeTracker()
    response = await ask(service(tracker, mode="flag"))
    ctx = await exported(tracker)
    assert ctx.metadata["guard_verdict"] == "pass"
    assert ctx.output["answer"] == response.reply_text
    assert ctx.output["cards"] == expected_cards()


async def test_exported_card_facts_hold_only_listing_fields():
    tracker = FakeTracker()
    await ask(service(tracker))
    ctx = await exported(tracker)
    for card in ctx.output["cards"]:
        assert set(card) == CARD_KEYS
    assert "buyer-1" not in json.dumps(ctx.output, ensure_ascii=False)


async def test_card_title_free_text_is_redacted_in_exported_output():
    tracker = FakeTracker()
    cards = [
        ProductCard(
            listing_id="l-9", title="Ốp lưng gọi 0912345678 buyer@example.com", price=1
        )
    ]
    await ask(service(tracker, cards=cards))
    ctx = await exported(tracker)
    title = ctx.output["cards"][0]["title"]
    assert "0912345678" not in title
    assert "buyer@example.com" not in title
    assert "[phone]" in title and "[email]" in title


async def test_trace_without_cards_exports_an_empty_card_list():
    tracker = FakeTracker()
    await ask(service(tracker, cards=[]))
    ctx = await exported(tracker)
    assert ctx.output["cards"] == []
    assert ctx.output["answer"]


async def test_inline_judge_input_holds_the_exported_card_facts():
    judge = Judge()
    tracker = FakeTracker()
    await ask(service(tracker, mode="hold", judge=judge))
    human = judge.messages[0][1][1]
    for card in expected_cards():
        assert card["listing_id"] in human
        assert card["title"] in human
        assert str(card["price"]) in human


def test_sdk_export_serialises_card_facts_into_the_root_observation_output():
    exporter = InMemorySpanExporter()
    client = Langfuse(
        public_key="pk-lf-test-cards",
        secret_key="sk-lf-test",
        base_url="http://127.0.0.1:1",
        span_exporter=exporter,
        tracer_provider=TracerProvider(),
    )
    tracker = LangfuseLLMTracker(
        instance_id="t", service_name="team-ai.test", client=client
    )
    tracker.export_trace(
        LLMTraceContext(
            run_name="shopping_assistant",
            request_id="req-3",
            tags=("assistant",),
            input="áo khoác",
            output={"answer": "Dạ", "cards": expected_cards()},
        )
    )
    client.flush()
    attrs = dict(exporter.get_finished_spans()[0].attributes or {})
    output = json.loads(attrs["langfuse.observation.output"])
    assert output == {"answer": "Dạ", "cards": expected_cards()}
