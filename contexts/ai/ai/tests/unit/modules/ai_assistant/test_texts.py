import pytest

from app.modules.business.ai_assistant.texts import vi
from app.modules.business.ai_assistant.texts.keys import Language, ReplyKey, TextKey


@pytest.mark.parametrize("language", list(Language))
def test_every_key_has_a_text(language: Language) -> None:
    texts = {Language.VI: (vi.TEXTS, vi.REPLIES)}[language]
    assert set(texts[0]) == set(TextKey)
    assert set(texts[1]) == set(ReplyKey)
    assert all(texts[0].values())
    assert all(all(replies) and replies for replies in texts[1].values())
