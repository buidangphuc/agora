"""Address service client for platform.identity.v1.AddressService."""

from __future__ import annotations

from typing import Any

from src.api.services.base_service import BaseService
from src.constants import gateway_endpoints as ep

_WARDS = {
    "Hà Nội": ("PROVINCE_HA_NOI", "00008"),
    "Hồ Chí Minh": ("PROVINCE_HO_CHI_MINH", "26740"),
    "Đà Nẵng": ("PROVINCE_DA_NANG", "20242"),
    "Cần Thơ": ("PROVINCE_CAN_THO", "31135"),
}


def address_units(province: str = "Hà Nội") -> dict[str, str]:
    """The province and one of its wards, as the address requests take them."""
    code, ward = _WARDS[province]
    return {"province": code, "wardCode": ward}


class AddressService(BaseService):
    def create_address(
        self,
        recipient_name: str,
        phone: str,
        street: str,
        province: str = "Hà Nội",
        is_default: bool = True,
    ) -> dict[str, Any]:
        """Create a delivery address for the authenticated principal. Flat payload."""
        return self.post(
            ep.ADDRESS_CREATE,
            {
                "recipientName": recipient_name,
                "phone": phone,
                "street": street,
                **address_units(province),
                "isDefault": is_default,
            },
        )

    def list_addresses(self) -> dict[str, Any]:
        return self.post(ep.ADDRESS_LIST, {})
