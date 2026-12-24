import json
import time
import uuid
from pathlib import Path
from types import SimpleNamespace
from typing import Any

import pytest
from langchain_core.messages import AIMessage

from app.bootstrap.services import _assistant_token_prices
from app.core.redaction import RedactionPolicy
from app.modules.ai.llm.langfuse import LangfuseLLMTracker, LLMTraceContext
from app.modules.ai.llm.router import ModelRouter
from app.modules.ai.llm.runtime import LLMInstance
from app.modules.business.ai_assistant import shopping
from app.modules.business.ai_assistant.arms import ArmAssignment
from app.modules.business.ai_assistant.grounding import GroundedCards
from app.modules.business.ai_assistant.guard import AnswerGuard, FeatureGuard
from app.modules.business.ai_assistant.schemas import (
    ProductCard,
    ShoppingAssistantRequest,
)
from app.modules.business.ai_assistant.shopping import (
    LLMAssistantReplier,
    MockAssistantReplier,
    ShoppingAssistantService,
)
from tests.factories import build_test_settings

SHARED_METADATA = (
    Path(__file__).parents[7]
    / "contexts/ai/eval/internal/langfuse/testdata/assistant_trace_metadata.json"
)
CARDS = [ProductCard(listing_id="l-1", title="Giày chạy bộ A", price=450000)]
GROUNDED_REPLY = "Dạ, **Giày chạy bộ A** giá 450.000đ"
PRICES = (100.0, 1000.0)
CHAT_MODEL = "openai:primary"
FALLBACK_MODEL = "openai:fallback"
PASS = json.dumps({"verdict": "pass", "critique": ""})
FAIL = json.dumps({"verdict": "fail", "critique": "wrong price"})


class Clock:
    def __init__(self) -> None:
        self.now = 50.0

    def perf_counter(self) -> float:
        return self.now


@pytest.fixture
def clock(monkeypatch: pytest.MonkeyPatch) -> Clock:
    clock = Clock()
    monkeypatch.setattr(time, "perf_counter", clock.perf_counter)
    return clock


class Recorder:
    def __init__(self) -> None:
        self.contexts: list[LLMTraceContext] = []

    def export_trace(self, context: LLMTraceContext) -> None:
        self.contexts.append(context)


class Model:
    def __init__(self, clock: Clock, *answers: Any, seconds: float = 1.2341) -> None:
        self.clock = clock
        self.answers = list(answers)
        self.seconds = seconds

    async def ainvoke(self, messages: Any, **kwargs: Any) -> Any:
        self.clock.now += self.seconds
        answer = self.answers.pop(0)
        if isinstance(answer, Exception):
            raise answer
        return answer


class Judge:
    def __init__(self, clock: Clock, *verdicts: str) -> None:
        self.clock = clock
        self.verdicts = list(verdicts)

    async def ainvoke(self, messages: Any, **kwargs: Any) -> Any:
        self.clock.now += 5
        return SimpleNamespace(content=self.verdicts.pop(0))


class Grounding:
    async def ground(self, query: str, **kwargs: Any) -> GroundedCards:
        return GroundedCards(cards=list(CARDS))


class Arms:
    def __init__(self, overrides: dict[str, Any]) -> None:
        self.overrides = overrides

    async def assign(self, principal_id: str) -> ArmAssignment:
        return ArmAssignment("candidate", "ok", "assistant-arm", self.overrides)


def answer(
    text: str = GROUNDED_REPLY,
    tokens: tuple[int, int] | None = (200, 100),
    target: str | None = CHAT_MODEL,
) -> Any:
    usage = tokens and {
        "input_tokens": tokens[0],
        "output_tokens": tokens[1],
        "total_tokens": sum(tokens),
    }
    metadata = {"llm_target": target} if target else {}
    return SimpleNamespace(
        content=text, usage_metadata=usage, response_metadata=metadata
    )


def service(
    replier: Any,
    tracker: Any,
    *,
    guard: AnswerGuard | None = None,
    arms: Any = None,
    prices: tuple[float, float] | None = PRICES,
) -> ShoppingAssistantService:
    priced = (
        {"token_prices": shopping.TokenPrices(CHAT_MODEL, *prices)} if prices else {}
    )
    return ShoppingAssistantService(
        Grounding(),  # type: ignore[arg-type]
        replier,
        redaction=RedactionPolicy(mode="redacted"),
        guard=guard,
        arms=arms,
        tracker=tracker,
        **priced,
    )


async def exported(replier: Any, **kwargs: Any) -> dict[str, Any]:
    tracker = Recorder()
    built = service(replier, tracker, **kwargs)
    await built.answer(ShoppingAssistantRequest(message="giá bao nhiêu"), trace={})
    if not tracker.contexts:
        await built.flush_traces(timeout_seconds=5)
    return dict(tracker.contexts[-1].metadata)


def guard(judge: Judge, mode: Any) -> AnswerGuard:
    return AnswerGuard(
        judge, config={"price": FeatureGuard(mode, "SAFE")}, timeout_seconds=5
    )


async def test_mock_reply_carries_latency_and_no_cost():
    metadata = await exported(MockAssistantReplier(), prices=None)
    assert type(metadata["latency_ms"]) is int
    assert metadata["latency_ms"] >= 1
    assert "token_cost" not in metadata


async def test_reported_usage_becomes_a_cost(clock: Clock):
    replier = LLMAssistantReplier(Model(clock, answer()), timeout_seconds=5)
    metadata = await exported(replier)
    assert metadata["latency_ms"] == 1235
    assert metadata["token_cost"] == 0.12


async def test_cost_is_rounded_to_six_decimals(clock: Clock):
    replier = LLMAssistantReplier(
        Model(clock, answer(tokens=(7, 11))), timeout_seconds=5
    )
    metadata = await exported(replier, prices=(0.15, 0.6))
    assert metadata["token_cost"] == 0.000008


@pytest.mark.parametrize("tokens", [None, (0, 0)])
async def test_a_provider_without_usage_leaves_no_cost(clock: Clock, tokens: Any):
    replier = LLMAssistantReplier(
        Model(clock, answer(tokens=tokens)), timeout_seconds=5
    )
    assert "token_cost" not in await exported(replier)


async def test_no_price_leaves_no_cost(clock: Clock):
    replier = LLMAssistantReplier(Model(clock, answer()), timeout_seconds=5)
    assert "token_cost" not in await exported(replier, prices=None)


async def test_a_rejected_model_answer_still_costs(clock: Clock):
    replier = LLMAssistantReplier(
        Model(clock, answer("**Áo khoác** giá 1đ")), timeout_seconds=5
    )
    assert (await exported(replier))["token_cost"] == 0.12


async def test_a_regenerated_answer_adds_its_usage(clock: Clock):
    replier = LLMAssistantReplier(Model(clock, answer(), answer()), timeout_seconds=5)
    metadata = await exported(replier, guard=guard(Judge(clock, FAIL, PASS), "hold"))
    assert metadata["token_cost"] == 0.24
    assert metadata["latency_ms"] == 12469


async def test_a_failed_model_call_makes_the_cost_unknown(clock: Clock):
    replier = LLMAssistantReplier(
        Model(clock, answer(), TimeoutError()), timeout_seconds=5
    )
    metadata = await exported(replier, guard=guard(Judge(clock, FAIL, PASS), "hold"))
    assert "token_cost" not in metadata


async def test_another_model_target_has_no_known_price(clock: Clock):
    replier = LLMAssistantReplier(
        Model(clock, answer(target="openai:other")), timeout_seconds=5
    )
    metadata = await exported(replier, arms=Arms({"model_target": "openai:other"}))
    assert "token_cost" not in metadata


class ProviderDown(Exception):
    status_code = 503


class Provider:
    def __init__(self, *answers: Any) -> None:
        self.answers = list(answers)

    async def ainvoke(self, messages: Any, **kwargs: Any) -> Any:
        reply = self.answers.pop(0)
        if isinstance(reply, Exception):
            raise reply
        return AIMessage(
            content=GROUNDED_REPLY,
            usage_metadata={
                "input_tokens": 200,
                "output_tokens": 100,
                "total_tokens": 300,
            },
        )


def chain(primary: Provider, fallback: Provider) -> LLMInstance:
    models = {CHAT_MODEL: primary, FALLBACK_MODEL: fallback}
    router = ModelRouter(
        build_test_settings(CHAT_MODEL=CHAT_MODEL, CHAT_FALLBACK_MODELS=FALLBACK_MODEL),
        model_builder=models.__getitem__,  # type: ignore[arg-type]
    )
    return LLMInstance(
        router=router,
        tracker=LangfuseLLMTracker(instance_id="t", service_name="t"),
    )


async def test_a_reply_of_the_first_model_of_the_chain_has_a_cost():
    llm = chain(Provider("ok"), Provider())
    metadata = await exported(LLMAssistantReplier(llm, timeout_seconds=5))
    assert metadata["token_cost"] == 0.12


def test_the_configured_prices_belong_to_the_chat_model():
    settings = build_test_settings(
        CHAT_MODEL=CHAT_MODEL,
        CHAT_FALLBACK_MODELS=FALLBACK_MODEL,
        ASSISTANT_INPUT_PRICE_PER_MILLION_TOKENS=0.15,
        ASSISTANT_OUTPUT_PRICE_PER_MILLION_TOKENS=0.6,
    )
    assert _assistant_token_prices(settings) == shopping.TokenPrices(
        CHAT_MODEL, 0.15, 0.6
    )


async def test_a_reply_of_a_fallback_model_has_no_known_price():
    llm = chain(Provider(ProviderDown()), Provider("ok"))
    metadata = await exported(LLMAssistantReplier(llm, timeout_seconds=5))
    assert "token_cost" not in metadata


async def test_one_fallback_answer_makes_the_cost_unknown(clock: Clock):
    llm = chain(Provider("ok", ProviderDown()), Provider("ok"))
    metadata = await exported(
        LLMAssistantReplier(llm, timeout_seconds=5),
        guard=guard(Judge(clock, FAIL, PASS), "hold"),
    )
    assert "token_cost" not in metadata


async def test_an_answer_of_an_unnamed_model_has_no_known_price(clock: Clock):
    replier = LLMAssistantReplier(Model(clock, answer(target=None)), timeout_seconds=5)
    assert "token_cost" not in await exported(replier)


async def test_latency_excludes_the_deferred_guard(clock: Clock):
    replier = LLMAssistantReplier(Model(clock, answer()), timeout_seconds=5)
    metadata = await exported(replier, guard=guard(Judge(clock, PASS), "flag"))
    assert metadata["guard_verdict"] == "pass"
    assert metadata["latency_ms"] == 1235


async def test_exported_metadata_equals_the_sample_that_eval_parses(
    clock: Clock, monkeypatch: pytest.MonkeyPatch
):
    from langfuse import Langfuse
    from opentelemetry.sdk.trace import TracerProvider
    from opentelemetry.sdk.trace.export.in_memory_span_exporter import (
        InMemorySpanExporter,
    )

    expected = json.loads(SHARED_METADATA.read_text(encoding="utf-8"))
    monkeypatch.setattr(
        shopping.uuid, "uuid4", lambda: uuid.UUID(expected["request_id"])
    )
    exporter = InMemorySpanExporter()
    client = Langfuse(
        public_key="pk-lf-figures",
        secret_key="sk-lf-test",  # pragma: allowlist secret
        base_url="http://127.0.0.1:1",
        span_exporter=exporter,
        tracer_provider=TracerProvider(),
    )
    tracker = LangfuseLLMTracker(
        instance_id="grpc-assistant", service_name="ai.assistant", client=client
    )
    replier = LLMAssistantReplier(
        Model(clock, answer(tokens=(234570, 100000))), timeout_seconds=5
    )
    await service(replier, tracker, prices=(0.1, 1.0)).answer(
        ShoppingAssistantRequest(message="giá bao nhiêu"), trace={}
    )
    client.flush()

    prefix = "langfuse.trace.metadata."
    attributes = exporter.get_finished_spans()[0].attributes or {}
    assert {
        key.removeprefix(prefix): value
        for key, value in attributes.items()
        if key.startswith(prefix)
    } == expected
