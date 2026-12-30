from __future__ import annotations

import grpc
import pytest

from app.transport.grpc._pb.platform.ai.v1 import ai_pb2
from tests.unit.transport.test_ai_servicer import _serving as serving_ai
from tests.unit.transport.test_recommendation_servicer import _md, _recommend

_EVERY_PERMISSION = (
    "listing.read,listing.write,admin,insight.view,audit.view,referral.view,"
    "referral.decide,plan.view,eval.admin,eval.label,staff.manage"
)


async def test_a_user_speaks_for_itself():
    metadata = _md("owner", "user", _EVERY_PERMISSION)

    async with serving_ai() as stub:
        with pytest.raises(grpc.aio.AioRpcError) as refused:
            await stub.ChatCopilot(
                ai_pb2.ChatCopilotRequest(buyer_message="hi", seller_id="other"),
                metadata=metadata,
            )
    _, service = await _recommend(metadata, user_id="u2", anonymous_id="device-1")

    assert refused.value.code() == grpc.StatusCode.PERMISSION_DENIED
    query = service.queries[0]
    assert (query.user_id, query.anonymous_id) == ("owner", "")
