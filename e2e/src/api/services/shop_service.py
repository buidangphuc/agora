"""Shop service client for platform.shop.v1.ShopService."""

from __future__ import annotations

from typing import Any

from src.api.services.address_service import address_units
from src.api.services.base_service import BaseService
from src.constants import gateway_endpoints as ep


class ShopService(BaseService):
    def create_shop(self, name: str, province: str = "Hà Nội") -> dict[str, Any]:
        return self.post(ep.SHOP_CREATE, {"name": name, **address_units(province)})["shop"]

    def get_shop(self, **by: str) -> dict[str, Any]:
        """By exactly one of shopId, slug or ownerId."""
        return self.post(ep.SHOP_GET, by)["shop"]

    def close_shop(self, shop_id: str) -> dict[str, Any]:
        return self.post(ep.SHOP_CLOSE, {"shopId": shop_id})["shop"]

    def reopen_shop(self, shop_id: str) -> dict[str, Any]:
        return self.post(ep.SHOP_REOPEN, {"shopId": shop_id})["shop"]

    def set_suspension(self, shop_id: str, suspended: bool, reason: str = "") -> dict[str, Any]:
        return self.post(
            ep.SHOP_SET_SUSPENSION,
            {"shopId": shop_id, "suspended": suspended, "reason": reason},
        )["shop"]
