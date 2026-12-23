from __future__ import annotations

import dataclasses
from collections.abc import AsyncIterator
from contextlib import asynccontextmanager
from typing import Any

import grpc
import pytest

from app.modules.business.ai_assistant.factory import build_ai_assistant_services
from app.modules.business.listing_screen.mock import MockScreenService
from app.modules.business.tag_classifier.service import TagClassifierService
from app.transport.grpc._pb.platform.ai.v1 import ai_pb2, ai_pb2_grpc
from app.transport.grpc.server import build_grpc_server
from app.transport.grpc.servicers.ai import ai_service_registration
from tests.factories import allow_all_limiter

SYNTH = "service-eval-synth"


class _Recorder:
    def __init__(self, inner: Any) -> None:
        self._inner = inner
        self.traces: list[dict[str, Any]] = []
        self.kwargs: list[dict[str, Any]] = []

    async def answer(self, request, **kwargs):
        self.kwargs.append(kwargs)
        result = await self._inner.answer(request, **kwargs)
        trace = kwargs.get("trace")
        self.traces.append(trace if trace is not None else {})
        return result


@asynccontextmanager
async def _serving() -> AsyncIterator[tuple[ai_pb2_grpc.AIServiceStub, _Recorder]]:
    services = build_ai_assistant_services()
    recorder = _Recorder(services.shopping)
    services = dataclasses.replace(services, shopping=recorder)
    server = build_grpc_server(
        registrations=(
            ai_service_registration(
                services,
                TagClassifierService(store=None),
                screen=MockScreenService("m"),
                require_ai_use=False,
            ),
        ),
        rate_limiter=allow_all_limiter(),
    )
    port = server.add_insecure_port("127.0.0.1:0")
    await server.start()
    try:
        async with grpc.aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            yield ai_pb2_grpc.AIServiceStub(channel), recorder
    finally:
        await server.stop(None)


def _md(pid: str | None, ptype: str, *scopes: str, extra=()):
    items = []
    if pid is not None:
        items += [
            ("x-principal-id", pid),
            ("x-principal-type", ptype),
            ("x-principal-scopes", ",".join(scopes)),
        ]
    return tuple(items) + tuple(extra)


async def _call(stub, md, message="tai nghe", user_id="b1"):
    return await stub.ShoppingAssistant(
        ai_pb2.ShoppingAssistantRequest(message=message, user_id=user_id),
        metadata=md,
    )


def _tags(recorder: _Recorder) -> list[str]:
    assert len(recorder.traces) == 1
    return list(recorder.traces[0].get("tags", []))


async def test_synthetic_principal_service_eval_synth_gets_synthetic_tag():
    """Scenario: The eval service principal produces a synthetic trace."""
    async with _serving() as (stub, recorder):
        await _call(stub, _md(SYNTH, "service", "ai:use"), user_id="")

    assert "synthetic" in _tags(recorder)
    assert recorder.kwargs[0].get("principal_id") == SYNTH


async def test_buyer_cannot_forge_synthetic_tag_by_message_or_header():
    """Scenario: A buyer cannot forge the tag."""
    async with _serving() as (stub, recorder):
        await _call(
            stub,
            _md("b1", "user", "ai:use", extra=(("x-synthetic", "true"),)),
            message="synthetic",
        )

    assert "synthetic" not in _tags(recorder)


async def test_buyer_principal_with_user_id_is_never_synthetic():
    """Scenario: A buyer principal is never synthetic."""
    async with _serving() as (stub, recorder):
        await _call(stub, _md("b1", "user", "ai:use"))

    assert "synthetic" not in _tags(recorder)
    assert recorder.kwargs[0].get("principal_id") == "b1"


async def test_user_principal_named_like_the_service_is_not_synthetic():
    """Scenario: A user principal named like the service is not synthetic."""
    async with _serving() as (stub, recorder):
        await _call(stub, _md(SYNTH, "user", "ai:use"))

    assert "synthetic" not in _tags(recorder)


async def test_missing_principal_is_never_synthetic():
    """Scenarios: A missing principal is refused, leaves no trace and is never synthetic."""
    tracker = _ExportRecorder(fail=False)
    async with _serving_traced(tracker) as stub:
        with pytest.raises(grpc.aio.AioRpcError) as refused:
            await _call(stub, _md(None, ""))

    assert refused.value.code() == grpc.StatusCode.UNAUTHENTICATED
    assert tracker.contexts == []


class _ExportRecorder:
    def __init__(self, fail: bool) -> None:
        self.fail = fail
        self.contexts: list[Any] = []

    def export_trace(self, context) -> None:
        self.contexts.append(context)
        if self.fail:
            raise ConnectionError("langfuse ingestion unavailable")

    def trace_config(self, context=None):
        self.contexts.append(context)
        if self.fail:
            raise ConnectionError("langfuse ingestion unavailable")
        return {}

    def flush(self) -> None:
        if self.fail:
            raise ConnectionError("langfuse ingestion unavailable")


@asynccontextmanager
async def _serving_traced(tracker) -> AsyncIterator[ai_pb2_grpc.AIServiceStub]:
    services = build_ai_assistant_services(tracker=tracker)
    server = build_grpc_server(
        registrations=(
            ai_service_registration(
                services,
                TagClassifierService(store=None),
                screen=MockScreenService("m"),
                require_ai_use=False,
            ),
        ),
        rate_limiter=allow_all_limiter(),
    )
    port = server.add_insecure_port("127.0.0.1:0")
    await server.start()
    try:
        async with grpc.aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            yield ai_pb2_grpc.AIServiceStub(channel)
    finally:
        await server.stop(None)


async def test_rpc_reply_key_joins_the_exported_trace():
    """Scenarios: The reply key joins the trace; Every reply carries the assistant tag."""
    tracker = _ExportRecorder(fail=False)
    async with _serving_traced(tracker) as stub:
        reply = await _call(
            stub,
            _md("buyer-principal-raw", "user", "ai:use"),
            user_id="buyer-principal-raw",
        )

    assert len(tracker.contexts) == 1
    ctx = tracker.contexts[0]
    assert reply.request_id
    assert ctx.metadata.get("request_id", ctx.request_id) == reply.request_id
    assert "assistant" in ctx.tags
    assert "buyer-principal-raw" not in str(ctx.metadata) + str(ctx.tags)


async def test_rpc_synthetic_principal_tag_is_exported():
    """Scenario: The eval service principal produces a synthetic trace."""
    tracker = _ExportRecorder(fail=False)
    async with _serving_traced(tracker) as stub:
        await _call(stub, _md(SYNTH, "service", "ai:use"), user_id="")

    assert "synthetic" in tracker.contexts[0].tags


async def test_rpc_tracing_failure_answers_ok_with_unchanged_reply():
    """Scenario: Tracing failure does not fail the reply."""
    async with _serving_traced(None) as stub:
        baseline = await _call(stub, _md("b1", "user", "ai:use"))
    tracker = _ExportRecorder(fail=True)
    async with _serving_traced(tracker) as stub:
        reply = await _call(stub, _md("b1", "user", "ai:use"))

    assert tracker.contexts
    assert reply.reply_text == baseline.reply_text
    assert reply.request_id
