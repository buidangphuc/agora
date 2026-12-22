import re
from typing import Final

from app.modules.business.ai_assistant.text import strip_accents

_UNVERIFIED_CLAIM: Final = re.compile(
    r"\b(?:bao hanh|chinh hang|hang that|hang auth\w*|authentic\w*"
    r"|doi tra|doi hang|hoan tra|hoan tien)\b"
)


def has_unverified_claim(text: str) -> bool:
    normalized = strip_accents(text.replace("đ", "d").replace("Đ", "D"))
    return _UNVERIFIED_CLAIM.search(normalized) is not None
