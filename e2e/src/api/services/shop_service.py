"""Shop service client for platform.shop.v1.ShopService."""

from __future__ import annotations

import uuid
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

    def update_shop(self, shop_id: str, version: str, **fields: Any) -> dict[str, Any]:
        body = {"shopId": shop_id, "expectedVersion": version, **fields}
        return self.post(ep.SHOP_UPDATE, body)["shop"]

    def my_shop(self) -> dict[str, Any]:
        return self.post(ep.SHOP_LIST_MINE, {})["shops"][0]

    def close_shop(self, shop_id: str) -> dict[str, Any]:
        return self.post(ep.SHOP_CLOSE, {"shopId": shop_id})["shop"]

    def reopen_shop(self, shop_id: str) -> dict[str, Any]:
        return self.post(ep.SHOP_REOPEN, {"shopId": shop_id})["shop"]

    def set_suspension(self, shop_id: str, suspended: bool, reason: str = "") -> dict[str, Any]:
        return self.post(
            ep.SHOP_SET_SUSPENSION,
            {
                "shopId": shop_id,
                "suspended": suspended,
                "reasonCode": "SHOP_SUSPENSION_REASON_OTHER",
                "reason": reason,
            },
        )["shop"]


def new_shop_name() -> str:
    return f"Shop E2E {uuid.uuid4().hex[:8]}"


def open_shop(token: str, name: str, province: str = "Hà Nội") -> dict[str, Any]:
    """The shop of the seller behind `token`; a repeat returns the one that exists."""
    service = ShopService(token=token)
    try:
        return service.create_shop(name, province)
    finally:
        service.close()


def rename_shop(token: str, name: str) -> dict[str, Any]:
    service = ShopService(token=token)
    try:
        shop = service.my_shop()
        return service.update_shop(shop["shopId"], shop["version"], name=name)
    finally:
        service.close()
