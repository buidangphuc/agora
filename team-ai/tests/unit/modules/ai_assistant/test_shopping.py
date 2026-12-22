from app.modules.business.ai_assistant.schemas import ProductCard
from app.modules.business.ai_assistant.shopping import MockAssistantReplier
from app.modules.business.ai_assistant.untrusted import with_data_rule


async def test_mock_replier_names_first_card_title_and_is_stable():
    """Scenario: Mock reply is deterministic over real cards."""
    cards = [
        ProductCard(listing_id="l-1", title="Giày chạy bộ A", price=450000),
        ProductCard(listing_id="l-2", title="Giày chạy bộ B", price=520000),
    ]
    replier = MockAssistantReplier()

    first = await replier.compose("giày chạy bộ", cards)
    second = await replier.compose("giày chạy bộ", cards)

    assert first.text == second.text
    assert first.backend == "mock"
    assert "Giày chạy bộ A" in first.text
    assert any(s in first.text for s in ("450.000", "450,000", "450000"))


class _RecordingLLM:
    def __init__(self, content: str) -> None:
        self.content = content
        self.calls: list[tuple[list, dict]] = []

    async def ainvoke(self, messages, **kwargs):
        from types import SimpleNamespace

        self.calls.append((messages, kwargs))
        return SimpleNamespace(content=self.content)


class _Prompts:
    def __init__(self, text: str) -> None:
        self.text = text
        self.versions: list[int | None] = []

    async def system_prompt(self, version: int | None = None) -> str:
        self.versions.append(version)
        return self.text


_CARDS = [ProductCard(listing_id="l-1", title="Giày chạy bộ A", price=450000)]
_REPLY = "Mình gợi ý **Giày chạy bộ A** giá 450.000đ nhé!"


async def test_llm_replier_sends_the_model_target_override_to_the_model():
    """Scenario: A model target override reaches the model."""
    from app.modules.business.ai_assistant.shopping import LLMAssistantReplier

    llm = _RecordingLLM(_REPLY)
    replier = LLMAssistantReplier(llm, timeout_seconds=1.0)

    reply = await replier.compose("giày", _CARDS, model_target="openai:fake-b")

    assert llm.calls[-1][1] == {"timeout": 1.0, "target": "openai:fake-b"}
    assert reply.backend == "llm_router"


async def test_llm_replier_without_overrides_uses_the_default_chain():
    from app.modules.business.ai_assistant.shopping import LLMAssistantReplier

    llm = _RecordingLLM(_REPLY)
    prompts = _Prompts("Prompt from Langfuse.")
    replier = LLMAssistantReplier(llm, timeout_seconds=1.0, prompts=prompts)

    await replier.compose("giày", _CARDS)

    assert llm.calls[-1][1] == {"timeout": 1.0}
    assert prompts.versions == []


async def test_llm_replier_fetches_the_prompt_version_override():
    """Scenario: A prompt version override selects that prompt."""
    from app.modules.business.ai_assistant.shopping import LLMAssistantReplier

    llm = _RecordingLLM(_REPLY)
    prompts = _Prompts("Prompt version three.")
    replier = LLMAssistantReplier(llm, timeout_seconds=1.0, prompts=prompts)

    await replier.compose("giày", _CARDS, prompt_version=3)

    assert prompts.versions == [3]
    assert llm.calls[-1][0][0] == ("system", with_data_rule("Prompt version three."))
