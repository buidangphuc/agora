"""Seeding and observation helpers for the order/inventory correctness scenarios.

Everything goes through the gateway (Connect JSON): a seller's listing, a buyer with an
address and a cart, checkout, cancel, and the listing's stock read back with GetListing.
Reservation RPCs are unreachable at the edge, so stock is the observable.
"""

from __future__ import annotations

import time
from collections.abc import Callable
from dataclasses import dataclass, field
from typing import Any

from src.api.services import (
    AddressService,
    AuthService,
    CartService,
    OrderService,
)
from src.models import User
from src.utils import data as fake

PASSWORD = "pass123"


@dataclass
class Actor:
    token: str
    user: User

    @property
    def id(self) -> str:
        return self.user.user_id


@dataclass
class Fixture:
    """Per-scenario bag kept in `world.state.extra["oic_inv"]`."""

    sellers: list[Actor] = field(default_factory=list)
    listings: list[str] = field(default_factory=list)
    buyer: Actor | None = None
    orders: list[dict[str, Any]] = field(default_factory=list)
    checkout_error: Exception | None = None
    started_ms: int = field(default_factory=lambda: int(time.time() * 1000) - 5_000)


def fixture(world) -> Fixture:
    return world.state.extra.setdefault("oic_inv", Fixture())


def _svc(world, cls, token: str | None):
    svc = cls(token=token)
    world.add_cleanup(svc.close)
    return svc


def register(world, role: str) -> Actor:
    name = fake.unique_username()
    token = _svc(world, AuthService, None).register(name, PASSWORD, role)
    return Actor(token=token, user=User(username=name, password=PASSWORD, role=role, token=token))


def make_buyer(world) -> Actor:
    buyer = register(world, "buyer")
    _svc(world, AddressService, buyer.token).create_address(
        recipient_name="Nguyen Van A",
        phone="0912345678",
        street="29 Lieu Giai",
        is_default=True,
    )
    fixture(world).buyer = buyer
    return buyer


def fill_cart(world, buyer: Actor, lines: list[tuple[str, int]]) -> None:
    cart = _svc(world, CartService, buyer.token)
    cart.clear_cart()
    for listing_id, quantity in lines:
        cart.add_to_cart(listing_id, quantity)


def checkout(world, buyer: Actor) -> list[dict[str, Any]]:
    """CreateOrder (COD) for the buyer's whole cart; returns the created orders."""
    res = _svc(world, OrderService, buyer.token).create_order(
        {"paymentMethod": "PAYMENT_METHOD_COD"}
    )
    orders = res.get("orders", [])
    assert orders, f"CreateOrder returned no orders: {res}"
    fixture(world).orders = orders
    return orders


def buyer_orders(world, buyer: Actor) -> list[dict[str, Any]]:
    return _svc(world, OrderService, buyer.token).list_buyer_orders().get("orders", [])


def poll(check: Callable[[], Any], timeout_s: float = 20.0, interval_s: float = 0.5) -> Any:
    """Return the first truthy `check()`; the last value when the deadline passes."""
    deadline = time.monotonic() + timeout_s
    value = check()
    while not value and time.monotonic() < deadline:
        time.sleep(interval_s)
        value = check()
    return value
