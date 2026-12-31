from collections.abc import AsyncIterator

from app.modules.platform.identity.schemas import PrincipalType


class EchoChatService:
    """Offline backend: echoes the message word by word."""

    async def stream(
        self,
        message: str,
        *,
        session_id: str,
        principal_id: str,
        request_id: str,
        deadline_seconds: float | None,
        principal_type: str = PrincipalType.USER,
    ) -> AsyncIterator[str]:
        for word in f"echo: {message}".split():
            yield word + " "
