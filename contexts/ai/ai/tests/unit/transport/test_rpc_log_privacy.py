from __future__ import annotations

import logging

import grpc
import pytest
from loguru import logger

from app.modules.business.ai_assistant.factory import build_ai_assistant_services
from app.modules.business.listing_screen.mock import MockScreenService
from app.modules.business.tag_classifier.service import TagClassifierService
from app.modules.platform.rate_limit.service import (
    InMemoryRateLimiter,
    RateLimitResult,
)
from app.transport.grpc._pb.platform.ai.v1 import ai_pb2, ai_pb2_grpc
from app.transport.grpc.server import build_grpc_server
from app.transport.grpc.servicers.ai import ai_service_registration

EMAIL = "a.b@example.com"
BUYER = "buyer-raw-id-7"


class _BrokenLimiter:
    async def check(self, key: str) -> RateLimitResult:
        raise ConnectionError(f"redis down for {key}")


@pytest.mark.parametrize(
    "limiter",
    [InMemoryRateLimiter(limit=5), _BrokenLimiter()],
    ids=["limiter-up", "limiter-down"],
)
async def test_shopping_assistant_rpc_logs_no_contact_data(limiter, caplog):
    caplog.set_level(logging.DEBUG)
    lines: list[str] = []
    sink = logger.add(
        lambda m: lines.append(str(m)),
        level="DEBUG",
        format="{message} | {extra} | {exception}",
    )
    server = build_grpc_server(
        registrations=(
            ai_service_registration(
                build_ai_assistant_services(),
                TagClassifierService(store=None),
                screen=MockScreenService("marker"),
                require_ai_use=False,
            ),
        ),
        rate_limiter=limiter,
    )
    port = server.add_insecure_port("127.0.0.1:0")
    await server.start()
    try:
        async with grpc.aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            reply = await ai_pb2_grpc.AIServiceStub(channel).ShoppingAssistant(
                ai_pb2.ShoppingAssistantRequest(
                    message=f"tai nghe, trả lời qua {EMAIL}",
                    user_id=BUYER,
                    previous_context=[f"mail của tôi là {EMAIL}"],
                ),
                metadata=(
                    ("x-principal-id", BUYER),
                    ("x-principal-type", "user"),
                    ("x-principal-scopes", ""),
                ),
            )
    finally:
        await server.stop(None)
        logger.remove(sink)

    assert reply.reply_text
    written = [*lines, *(record.getMessage() for record in caplog.records)]
    assert any("shopping_assistant.query" in line for line in lines)
    assert any("[email]" in line for line in lines)
    for line in written:
        assert EMAIL not in line
        assert BUYER not in line
