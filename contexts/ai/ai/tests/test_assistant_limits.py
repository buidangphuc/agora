"""The assistant bounds the question and the earlier turns it reads."""

from __future__ import annotations

import grpc
from google.rpc import error_details_pb2, status_pb2

from app.modules.business.ai_assistant.schemas import ShoppingAssistantRequest
from app.transport.grpc._pb.platform.ai.v1 import ai_pb2
from tests.unit.transport.test_ai_servicer import _fails, _md, _serving


async def test_a_long_question_is_refused():
    async with _serving() as stub:
        error = await _fails(
            stub.ShoppingAssistant(
                ai_pb2.ShoppingAssistantRequest(message="đ" * 1001),
                metadata=_md("u1", "ai:use"),
            )
        )
    assert error.code() == grpc.StatusCode.INVALID_ARGUMENT
    trailing = dict(error.trailing_metadata())
    status = status_pb2.Status.FromString(trailing["grpc-status-details-bin"])
    info = error_details_pb2.ErrorInfo()
    assert status.details[0].Unpack(info)
    assert (info.domain, info.reason) == ("ai", "ASSISTANT_MESSAGE_LENGTH")
    assert dict(info.metadata) == {"max": "1000"}
    assert ShoppingAssistantRequest(message="đ" * 1000).message


def test_only_the_last_turns_are_kept():
    turns = [str(i) for i in range(15)]
    request = ShoppingAssistantRequest(message="x", previous_context=turns)
    assert request.previous_context == turns[5:]
