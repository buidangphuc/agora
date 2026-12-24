"""Sharing service: resolve a short share link to its target.

Gateway Connect/JSON RPCs for platform.sharing.v1.SharingService.
"""

from __future__ import annotations

from .base_service import BaseService

_SVC = "/platform.sharing.v1.SharingService"


class SharingService(BaseService):
    def resolve_share_link(self, short_code: str) -> dict:
        return self.post(f"{_SVC}/ResolveShareLink", {"shortCode": short_code})
