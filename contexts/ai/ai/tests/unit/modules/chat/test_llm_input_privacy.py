from collections.abc import AsyncIterator
from typing import Any, cast

from langchain_core.messages import AIMessageChunk, HumanMessage

from app.modules.ai.llm.prompt import PromptProvider
from app.modules.ai.llm.runtime import LLMInstance
from app.modules.ai.llm.session import InMemorySessionStore
from app.modules.business.chat.factory import CHAT_QUOTA_RESOURCE
from app.modules.business.chat.service import LLMChatService
from app.modules.platform.quota.models import QuotaPolicy

PHONE = "0912 345 678"
CITIZEN_ID = "079123456789"


class _RecordingLLM:
    def __init__(self) -> None:
        self.inputs: list[list[Any]] = []

    async def astream(self, input: Any, **kwargs: Any) -> AsyncIterator[Any]:
        self.inputs.append(list(input))
        yield AIMessageChunk(content="ok")


async def test_spaced_phone_and_cccd_never_reach_the_model():
    llm = _RecordingLLM()
    service = LLMChatService(
        cast(LLMInstance, llm),
        first_token_timeout=3.0,
        quota=None,
        quota_policy=QuotaPolicy(
            resource=CHAT_QUOTA_RESOURCE, limit=2, window_seconds=3600
        ),
        sessions=InMemorySessionStore(ttl_seconds=100, max_turns=5, max_chars=1000),
        prompts=PromptProvider(None),
        tracker=None,
    )
    for message in (f"gọi {PHONE}, CCCD {CITIZEN_ID}", "còn hàng không?"):
        async for _ in service.stream(
            message,
            session_id="s1",
            principal_id="u1",
            request_id="r1",
            deadline_seconds=None,
        ):
            pass

    first, second = llm.inputs
    assert isinstance(first[-1], HumanMessage)
    assert first[-1].content == "gọi [phone], CCCD [id]"
    assert any("[phone]" in str(m.content) for m in second[:-1])
    for message in first + second:
        for secret in (PHONE, PHONE.replace(" ", ""), CITIZEN_ID):
            assert secret not in str(message.content)
