from __future__ import annotations

import hashlib
import hmac
from typing import Any

from recsys.config import Settings


class UserErasedError(Exception):
    pass


class ErasedUsers:
    def __init__(self, settings: Settings) -> None:
        self.key = f"{settings.cache_prefix}:erased_users"
        self._secret = settings.erasure_tombstone_secret.encode("utf-8")

    def _member(self, user_id: str) -> str:
        return hmac.new(self._secret, user_id.encode("utf-8"), hashlib.sha256).hexdigest()

    def remember(self, redis: Any, user_id: str) -> None:
        redis.sadd(self.key, self._member(user_id))

    def contains(self, redis: Any, user_id: str) -> bool:
        return bool(redis.sismember(self.key, self._member(user_id)))
