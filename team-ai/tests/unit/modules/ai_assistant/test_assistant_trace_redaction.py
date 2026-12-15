from __future__ import annotations

import asyncio
import json
from types import SimpleNamespace

from app.core.redaction import RedactionPolicy
from app.modules.business.ai_assistant.factory import build_ai_assistant_services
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

CARDS = [ProductCard(listing_id="l-1", title="Giày chạy bộ A", price=450000)]
NATIONAL_ID = "012345678901"
EMAIL = "buyer@example.com"
PHONE = "0912345678"
ECHO = f"Mình đã ghi nhận email {EMAIL}, số {PHONE} và CCCD {NATIONAL_ID}."


class FakeTracker:
    def __init__(self):
        self.contexts = []

    def export_trace(self, context):
        self.contexts.append(context)


class Grounding:
    async def ground(self, query, **kwargs):
        return GroundedCards(cards=list(CARDS))


class EchoReplier:
    async def compose(self, message, cards, **kwargs):
        return AssistantReply(ECHO, "llm_router")


class Judge:
    async def ainvoke(self, messages, *args, **kwargs):
        return SimpleNamespace(content=json.dumps({"verdict": "pass", "critique": ""}))


async def ask(service, message):
    return await service.answer(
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


def assert_masked(text):
    assert NATIONAL_ID not in text
    assert EMAIL not in text
    assert PHONE not in text


async def test_national_id_in_question_is_masked_in_exported_trace_input():
    tracker = FakeTracker()
    services = build_ai_assistant_services(
        grounding=Grounding(), replier=EchoReplier(), tracker=tracker
    )
    await ask(services.shopping, f"tư vấn giúp mình, CCCD {NATIONAL_ID}")
    ctx = await exported(tracker)
    assert NATIONAL_ID not in ctx.input
    assert "[id]" in ctx.input


async def test_pii_echoed_in_reply_is_masked_in_exported_trace_output():
    tracker = FakeTracker()
    services = build_ai_assistant_services(
        grounding=Grounding(), replier=EchoReplier(), tracker=tracker
    )
    response = await ask(services.shopping, "tư vấn giúp mình")
    ctx = await exported(tracker)
    assert response.reply_text == ECHO
    assert_masked(ctx.output["answer"])


async def test_pii_echoed_in_reply_is_masked_in_deferred_flag_export():
    tracker = FakeTracker()
    guard = AnswerGuard(
        Judge(),
        config={"general": FeatureGuard(mode="flag", safe_answer="")},
        timeout_seconds=0.5,
    )
    service = ShoppingAssistantService(
        Grounding(),
        EchoReplier(),
        redaction=RedactionPolicy(mode="redacted", mask_national_id=True),
        guard=guard,
        tracker=tracker,
    )
    response = await ask(service, "tư vấn giúp mình")
    ctx = await exported(tracker)
    assert response.reply_text == ECHO
    assert_masked(ctx.output["answer"])
