import hashlib
import hmac
import json
from typing import Any

import pytest
from langchain_core.language_models.fake_chat_models import FakeListChatModel
from langfuse import Langfuse
from langfuse._client.resource_manager import LangfuseResourceManager
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export.in_memory_span_exporter import InMemorySpanExporter
from pydantic import BaseModel

from app.modules.ai.llm import langfuse as tracking
from app.modules.ai.llm.langfuse import LLMTraceContext
from tests.factories import build_test_settings

PHONE = "0912 345 678"
EMAIL = "a.b@example.com"
PERSONAL = f"gọi {PHONE}, {EMAIL}, CCCD 079123456789"
MASKED = "gọi [phone], [email], CCCD [id]"
REQUEST_ID = "0912345678901234567890123456789a"
LISTING_ID = "09123456-7890-1234-5678-901234567890"


def mask(value: Any) -> Any:
    from app.modules.ai.llm.trace_mask import mask_trace_content

    return mask_trace_content(data=value)


class _FailingModel(FakeListChatModel):
    def _call(self, *args: Any, **kwargs: Any) -> str:
        raise ValueError(f"provider refused: {PERSONAL}")


@pytest.fixture
def traced(monkeypatch: pytest.MonkeyPatch):
    LangfuseResourceManager.reset()
    exporter = InMemorySpanExporter()

    def with_memory_exporter(**kwargs: Any) -> Langfuse:
        return Langfuse(
            **kwargs, span_exporter=exporter, tracer_provider=TracerProvider()
        )

    monkeypatch.setattr("langfuse.Langfuse", with_memory_exporter)
    settings = build_test_settings(
        LANGFUSE_PUBLIC_KEY="pk",
        LANGFUSE_SECRET_KEY="sk",
        LANGFUSE_BASE_URL="http://127.0.0.1:1",
        LANGFUSE_USER_ID_HMAC_KEY="k",
    )
    tracker = tracking.build_langfuse_tracker(
        settings, instance_id="t", service_name="ai.test"
    )

    def attributes() -> list[dict[str, Any]]:
        tracker.flush()
        return [dict(s.attributes or {}) for s in exporter.get_finished_spans()]

    yield tracker, attributes
    LangfuseResourceManager.reset()


async def test_model_callback_trace_is_masked(traced: Any):
    tracker, attributes = traced
    model = FakeListChatModel(responses=[f"Shop trả lời: {PERSONAL}"])
    await model.ainvoke(
        PERSONAL,
        config=tracker.trace_config(LLMTraceContext(metadata={"note": PERSONAL})),
    )

    (span,) = attributes()
    assert MASKED in json.loads(span["langfuse.observation.input"])[0]["content"]
    assert MASKED in json.loads(span["langfuse.observation.output"])["content"]
    assert PHONE not in str(span)
    assert EMAIL not in str(span)
    assert "079123456789" not in str(span)


async def test_chat_spans_carry_request_id_and_pseudonym_never_the_raw_id(
    traced: Any,
):
    tracker, attributes = traced
    model = FakeListChatModel(responses=["ok"])
    await model.ainvoke(
        "hello",
        config=tracker.trace_config(
            LLMTraceContext(
                run_name="chat",
                user_id="buyer-raw-id-7",
                session_id="s1",
                request_id=REQUEST_ID,
                tags=("grpc", "chat"),
            )
        ),
    )

    (span,) = attributes()
    pseudonym = hmac.new(b"k", b"buyer-raw-id-7", hashlib.sha256).hexdigest()
    metadata = "langfuse.observation.metadata."
    assert span[f"{metadata}langfuse_user_id"] == pseudonym
    assert span[f"{metadata}request_id"] == REQUEST_ID
    assert "buyer-raw-id-7" not in str(span)


async def test_provider_error_text_is_masked(traced: Any):
    tracker, attributes = traced
    with pytest.raises(ValueError, match="provider refused"):
        await _FailingModel(responses=["x"]).ainvoke(
            "hello", config=tracker.trace_config()
        )

    (span,) = attributes()
    assert span["langfuse.observation.level"] == "ERROR"
    assert MASKED in span["langfuse.observation.status_message"]
    assert PHONE not in str(span)


def test_exported_trace_is_masked_and_keeps_its_figures(traced: Any):
    tracker, attributes = traced
    tracker.export_trace(
        LLMTraceContext(
            run_name="shopping_assistant",
            user_id="buyer-1",
            session_id=f"s {PHONE}",
            request_id=REQUEST_ID,
            tags=("assistant", f"note:{PHONE}"),
            metadata={
                "note": PERSONAL,
                "nested": {"contact": [PERSONAL]},
                "arm": "candidate",
                "latency_ms": 1235,
                "token_cost": 0.123456789,
            },
            input=PERSONAL,
            output={
                "answer": PERSONAL,
                "cards": [{"listing_id": LISTING_ID, "price": 850000000}],
            },
        )
    )

    (span,) = attributes()
    assert PHONE not in str(span)
    assert EMAIL not in str(span)
    metadata = {
        key.removeprefix("langfuse.trace.metadata."): value
        for key, value in span.items()
        if key.startswith("langfuse.trace.metadata.")
    }
    assert metadata["note"] == MASKED
    assert json.loads(metadata["nested"]) == {"contact": [MASKED]}
    assert metadata["arm"] == "candidate"
    assert metadata["request_id"] == REQUEST_ID
    assert metadata["latency_ms"] == "1235"
    assert metadata["token_cost"] == "0.123456789"
    output = json.loads(span["langfuse.observation.output"])
    assert output["cards"] == [{"listing_id": LISTING_ID, "price": 850000000}]


@pytest.mark.parametrize(
    "value",
    [
        "0.123456789",
        REQUEST_ID,
        LISTING_ID,
        f"https://cdn.example/p/{LISTING_ID}.jpg",
        "a" * 64,
        1235,
        0.5,
        True,
        None,
    ],
)
def test_figures_and_ids_are_left_alone(value: Any):
    assert mask(value) == value


@pytest.mark.parametrize("value", ["0912345678", "0912.345.678", "4111111111111111"])
def test_a_bare_phone_or_card_number_is_not_a_figure(value: str):
    assert mask(value) in ("[phone]", "[card]")


@pytest.mark.parametrize(
    ("value", "masked"),
    [
        (f"key sk-{REQUEST_ID} bad", "key [secret] bad"),
        (f"key sk-lf-{LISTING_ID} bad", "key [secret] bad"),
        (f"Authorization: Bearer {REQUEST_ID}", "Authorization: [secret]"),
        (f"Authorization: Bearer {'a1' * 32}", "Authorization: [secret]"),
        (f"Authorization: Bearer {LISTING_ID}", "Authorization: [secret]"),
        (f"from {LISTING_ID}@example.com", "from [email]"),
        (f"from {REQUEST_ID}@example.com", "from [email]"),
        (
            f"request {REQUEST_ID} used sk-{REQUEST_ID}, call {PHONE}",
            f"request {REQUEST_ID} used [secret], call [phone]",
        ),
    ],
)
def test_a_secret_or_address_that_holds_an_id_is_masked(value: str, masked: str):
    assert mask(value) == masked


def test_objects_are_walked_and_never_sent_raw():
    class Contact(BaseModel):
        phone: str

    class Opaque:
        def __str__(self) -> str:
            return PERSONAL

    assert mask((Contact(phone=PHONE), Opaque())) == [
        {"phone": "[phone]"},
        MASKED,
    ]


def test_a_mask_error_drops_the_content(monkeypatch: pytest.MonkeyPatch, traced: Any):
    from app.modules.ai.llm import trace_mask

    tracker, attributes = traced

    def broken(value: str) -> str:
        raise RuntimeError(value)

    monkeypatch.setattr(trace_mask, "_mask_text", broken)
    assert mask(PERSONAL) == "[redacted]"
    tracker.export_trace(LLMTraceContext(input=PERSONAL, metadata={"note": PERSONAL}))

    (span,) = attributes()
    assert span["langfuse.observation.input"] == "[redacted]"
    assert PHONE not in str(span)
    assert EMAIL not in str(span)
