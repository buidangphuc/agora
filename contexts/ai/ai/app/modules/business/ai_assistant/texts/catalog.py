from typing import Final

from app.modules.business.ai_assistant.texts import vi
from app.modules.business.ai_assistant.texts.keys import Language, ReplyKey, TextKey

_TEXTS: Final = {Language.VI: vi.TEXTS}
_REPLIES: Final = {Language.VI: vi.REPLIES}


def text(key: TextKey, language: Language = Language.VI, **values: object) -> str:
    return _TEXTS[language][key].format(**values)


def replies(key: ReplyKey, language: Language = Language.VI) -> list[str]:
    return list(_REPLIES[language][key])
