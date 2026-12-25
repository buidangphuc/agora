import re
from typing import Final

from app.core.text import strip_accents

_UNVERIFIED_CLAIM: Final = re.compile(
    r"\b(?:bao hanh|chinh hang|hang that|hang auth\w*|authentic\w*"
    r"|doi tra|doi hang|hoan tra|hoan tien)\b"
)


def has_unverified_claim(text: str) -> bool:
    return _UNVERIFIED_CLAIM.search(strip_accents(text)) is not None
