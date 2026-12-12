from langfuse import Langfuse
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export.in_memory_span_exporter import InMemorySpanExporter

from app.modules.ai.llm.langfuse import LangfuseLLMTracker, LLMTraceContext


def test_export_trace_reaches_the_installed_langfuse_sdk_with_tags_and_metadata():
    """Scenario: A price question is classified as price (the exported trace carries the tag)."""
    exporter = InMemorySpanExporter()
    client = Langfuse(
        public_key="pk-lf-test",
        secret_key="sk-lf-test",
        base_url="http://127.0.0.1:1",
        span_exporter=exporter,
        tracer_provider=TracerProvider(),
    )
    tracker = LangfuseLLMTracker(
        instance_id="t",
        service_name="team-ai.test",
        client=client,
        user_id_hmac_key="k",
    )
    tracker.export_trace(
        LLMTraceContext(
            run_name="shopping_assistant",
            user_id="buyer-1",
            request_id="req-1",
            tags=("assistant", "feature:price", "arm:control"),
            metadata={"feature": "price", "arm_overrides": ["guard_config"]},
        )
    )
    client.flush()
    spans = exporter.get_finished_spans()
    assert [s.name for s in spans] == ["shopping_assistant"]
    attrs = dict(spans[0].attributes or {})
    assert {"assistant", "feature:price", "arm:control"} <= set(
        attrs["langfuse.trace.tags"]
    )
    assert attrs["langfuse.trace.metadata.request_id"] == "req-1"
    assert attrs["langfuse.trace.metadata.feature"] == "price"
    assert attrs["langfuse.trace.metadata.arm_overrides"] == '["guard_config"]'
    assert "buyer-1" not in str(attrs)
