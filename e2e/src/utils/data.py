"""Random Vietnamese test-data generators (mirrors bds `data.utils.ts` fakerVI)."""

from __future__ import annotations

try:
    from faker import Faker

    _fake = Faker("vi_VN")
except ImportError:
    _fake = None

import random
import secrets
import uuid


def unique_username(prefix: str = "e2e") -> str:
    """The login of a new account: a random Vietnamese mobile number.

    An account logs in with a phone number, so every helper that keeps a `username`
    keeps this number. The prefix is ignored: a number has no room for it. The local
    stack keeps old accounts and register() falls back to login on AlreadyExists, so
    a number that is drawn twice reuses an old account; with 5 * 10^8 numbers and
    50,000 old accounts that is one new account in 10,000.
    """
    return f"0{secrets.choice('35789')}{secrets.randbelow(10**8):08d}"


def display_name(prefix: str = "E2E") -> str:
    return f"{prefix} {uuid.uuid4().hex[:12]}"


def vietnamese_name() -> str:
    if _fake:
        return _fake.name()
    return "Nguyen Van A"


def phone_number() -> str:
    if _fake:
        return _fake.phone_number()
    return f"090{random.randint(1000000, 9999999)}"


def listing_title(brand: str = "Sản phẩm") -> str:
    if _fake:
        return f"{brand} {_fake.word().capitalize()} {_fake.random_number(digits=3)}"
    return f"{brand} Test Item {random.randint(100, 999)}"


def price_vnd(minimum: int = 100_000, maximum: int = 50_000_000) -> int:
    if _fake:
        return _fake.random_int(min=minimum, max=maximum, step=10_000)
    return random.randrange(minimum, maximum, 10_000)
