from __future__ import annotations

from collections.abc import AsyncIterator

import grpc
import pytest

from app.modules.platform.rate_limit.service import InMemoryRateLimiter
from app.transport.grpc._pb.platform.chat.v1 import chat_pb2, chat_pb2_grpc
from app.transport.grpc.server import build_grpc_server
from app.transport.grpc.servicers.chat import chat_service_registration


class _CountingChat:
    def __init__(self) -> None:
        self.callers: list[str] = []

    async def stream(self, message: str, **kwargs) -> AsyncIterator[str]:
        self.callers.append(kwargs["principal_id"])
        yield "ok"


async def test_one_principal_over_the_limit_does_not_affect_another():
    chat = _CountingChat()
    server = build_grpc_server(
        registrations=(chat_service_registration(chat, require_ai_use=False),),
        rate_limiter=InMemoryRateLimiter(
            limit=2, window_seconds=60, clock=lambda: 30.0
        ),
    )
    port = server.add_insecure_port("127.0.0.1:0")
    await server.start()

    try:
        async with grpc.aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            stub = chat_pb2_grpc.ChatServiceStub(channel)

            async def ask(principal_id: str) -> list[tuple[str, bool]]:
                call = stub.StreamChat(
                    chat_pb2.StreamChatRequest(session_id="s", message="hi"),
                    metadata=(
                        ("x-principal-id", principal_id),
                        ("x-principal-type", "user"),
                        ("x-principal-scopes", ""),
                    ),
                )
                return [(reply.delta, reply.done) async for reply in call]

            whole = [("ok", False), ("", True)]
            assert await ask("u1") == whole
            assert await ask("u1") == whole
            with pytest.raises(grpc.aio.AioRpcError) as refused:
                await ask("u1")
            assert await ask("u2") == whole
    finally:
        await server.stop(None)

    assert refused.value.code() == grpc.StatusCode.RESOURCE_EXHAUSTED
    assert chat.callers == ["u1", "u1", "u2"]
