from __future__ import annotations

from typing import Any

from src.api.services import AddressService


def create_address(world, buyer, city: str, is_default: bool = True) -> dict[str, Any]:
    svc = AddressService(token=buyer.token)
    world.add_cleanup(svc.close)
    res = svc.create_address(
        recipient_name="Nguyen Van A",
        phone="0912345678",
        street="29 Lieu Giai",
        city=city,
        ward="Phuong Lieu Giai",
        district="Quan Ba Dinh",
        is_default=is_default,
    )
    address = res.get("address", {})
    assert address.get("id"), f"CreateAddress returned no address: {res}"
    return address


def list_addresses(world, buyer) -> list[dict[str, Any]]:
    svc = AddressService(token=buyer.token)
    world.add_cleanup(svc.close)
    return svc.list_addresses().get("addresses", [])
