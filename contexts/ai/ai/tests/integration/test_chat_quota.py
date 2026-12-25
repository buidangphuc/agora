from collections.abc import AsyncIterator
from datetime import UTC, datetime
from typing import Any

import grpc
import pytest
from langchain_core.messages import AIMessageChunk

from app.bootstrap.application import create_app
from app.modules.ai.llm import runtime
from app.transport.grpc._pb.platform.chat.v1 import chat_pb2, chat_pb2_grpc
from tests.factories import api_client_for, build_test_settings

WINDOW_SECONDS = 3600
NOW = datetime(2026, 1, 1, 8, 50, tzinfo=UTC)
WHOLE_REPLY = [("ok", False), ("", True)]


class _FakeLLM:
    tracker = None

    def __init__(self) -> None:
        self.calls = 0

    async def astream(self, messages: Any, **kwargs: Any) -> AsyncIterator[Any]:
        self.calls += 1
        yield AIMessageChunk(content="ok")


async def _ask(
    stub: chat_pb2_grpc.ChatServiceStub, principal_id: str
) -> list[tuple[str, bool]]:
    call = stub.StreamChat(
        chat_pb2.StreamChatRequest(session_id="s", message="hi"),
        metadata=(
            ("x-principal-id", principal_id),
            ("x-principal-type", "user"),
            ("x-principal-scopes", "ai:use"),
        ),
        timeout=10,
    )
    return [(reply.delta, reply.done) async for reply in call]


async def test_the_configured_reply_quota_refuses_the_next_chat_of_that_buyer_only(
    monkeypatch: pytest.MonkeyPatch,
):
    llm = _FakeLLM()
    monkeypatch.setattr(runtime, "build_llm_instance", lambda *a, **k: llm)
    app = create_app(
        settings=build_test_settings(
            GRPC_HOST="127.0.0.1",
            CHAT_BACKEND="llm_router",
            QUOTA_CHAT_REPLIES_PER_WINDOW=2,
            QUOTA_CHAT_WINDOW_SECONDS=WINDOW_SECONDS,
        )
    )

    async with api_client_for(app):
        monkeypatch.setattr(app.state.resources.quota, "_clock", lambda: NOW)
        address = f"127.0.0.1:{app.state.grpc_port}"
        async with grpc.aio.insecure_channel(address) as channel:
            stub = chat_pb2_grpc.ChatServiceStub(channel)
            assert await _ask(stub, "u1") == WHOLE_REPLY
            assert await _ask(stub, "u1") == WHOLE_REPLY
            with pytest.raises(grpc.aio.AioRpcError) as refused:
                await _ask(stub, "u1")
            assert llm.calls == 2
            assert await _ask(stub, "u2") == WHOLE_REPLY

    assert refused.value.code() == grpc.StatusCode.RESOURCE_EXHAUSTED
    assert refused.value.details() == "quota exceeded"
    trailers = dict(refused.value.trailing_metadata() or ())
    assert trailers["retry-after"] == "600"
