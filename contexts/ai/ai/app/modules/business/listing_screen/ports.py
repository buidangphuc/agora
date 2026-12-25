from collections.abc import Sequence
from dataclasses import dataclass
from enum import Enum
from typing import Final, Protocol

MAX_FIELD_CHARS: Final = 8000


class ScreenVerdict(str, Enum):
    ALLOW = "allow"
    REVIEW = "review"


@dataclass(frozen=True, slots=True)
class ScreenResult:
    verdict: ScreenVerdict
    reasons: Sequence[str]
    backend: str
    unreadable: bool = False


class ScreenService(Protocol):
    async def screen(
        self,
        *,
        title: str,
        description: str,
        listing_id: str = "",
        category_id: str = "",
    ) -> ScreenResult:
        """Screen one listing's text; raises ``ServiceUnavailableError``."""
        ...
