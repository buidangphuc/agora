"""Black-box helpers for change promotion-admin-campaigns (initiative p10-backend-gaps).

Everything goes through the gateway (Connect JSON). Campaigns that are only set-up are created as
the owning seller (audit-free); admin-path creates, cancels and edits are the behaviour under test.
Service-only hold RPCs go through `flash_hold_support` (grpcurl). Direct SQL is limited to
fixture shaping (ending a campaign) and reading nothing the API does not expose.
"""

from __future__ import annotations

import subprocess
import uuid
from typing import Any

import httpx

from tests.e2e.support import admin_vouchers_support as av
from tests.e2e.support import audit_support as aud
from tests.e2e.support.world import World

FLASH = "/platform.promotion.v1.FlashSaleService/"
FLAG_KEY = "flash-sale-enabled"
LISTING_PRICE = 5_000_000
SALE_PRICE = 4_000_000
SCHEDULED = "CAMPAIGN_STATUS_SCHEDULED"
ACTIVE = "CAMPAIGN_STATUS_ACTIVE"
CANCELLED = "CAMPAIGN_STATUS_CANCELLED"

iso = av.iso
code_of = av.code_of
message_of = av.message_of
error_info = av.error_info


def state(world: World) -> dict:
    return world.state.extra.setdefault("ac", {})


def gw(token: str | None, method: str, body: dict[str, Any]) -> httpx.Response:
    return av.gw_path(token, FLASH + method, body)


def campaign_of(resp: httpx.Response) -> dict[str, Any]:
    assert resp.status_code == 200, f"{resp.status_code} {resp.text}"
    campaign = resp.json().get("campaign") or {}
    assert campaign.get("id"), f"no campaign in response: {resp.text}"
    return campaign


def make_listing(world: World, seller_token: str, price: int = LISTING_PRICE) -> str:
    from src.models import Listing

    world.service_factory.set_token(seller_token)
    listing = Listing(
        title=f"[E2E][AdminCampaign] {uuid.uuid4().hex[:8]}",
        category_id="cat-electronics",
        price=price,
        stock=100,
        status="published",
        description="Sản phẩm seed tự động cho admin campaigns E2E.",
    )
    world.service_factory.listing.create_listing(listing)
    assert listing.listing_id, "listing was not created"
    return str(listing.listing_id)


def seller_campaign(
    seller_token: str,
    listing_id: str,
    *,
    stock_cap: int = 10,
    sale_price: int = SALE_PRICE,
    starts_in_s: float = -3600,
    ends_in_s: float = 86400 * 5,
) -> str:
    resp = gw(
        seller_token,
        "CreateCampaign",
        {
            "listingId": listing_id,
            "salePrice": str(sale_price),
            "stockCap": str(stock_cap),
            "startsAt": iso(offset_s=starts_in_s),
            "endsAt": iso(offset_s=ends_in_s),
        },
    )
    return campaign_of(resp)["id"]


def all_campaigns(
    token: str, statuses: list[str] | None = None, max_pages: int = 60
) -> tuple[list[dict[str, Any]], bool]:
    found: list[dict[str, Any]] = []
    disabled = False
    cursor = ""
    for _ in range(max_pages):
        body: dict[str, Any] = {"page": {"pageSize": 200, "cursor": cursor}}
        if statuses:
            body["statuses"] = statuses
        resp = gw(token, "ListCampaigns", body)
        assert resp.status_code == 200, f"ListCampaigns {resp.status_code}: {resp.text}"
        data = resp.json()
        found.extend(data.get("campaigns") or [])
        disabled = disabled or bool(data.get("flashSaleDisabled"))
        cursor = (data.get("page") or {}).get("nextCursor") or ""
        if not cursor:
            break
    return found, disabled


def find(token: str, campaign_id: str, statuses: list[str] | None = None) -> dict[str, Any] | None:
    campaigns, _ = all_campaigns(token, statuses)
    for c in campaigns:
        if c.get("id") == campaign_id:
            return c
    return None


def audit_events(world: World, campaign_id: str, action: str) -> list[dict]:
    return [
        e
        for e in aud.events_for(world, "flash_sale", campaign_id, action=action)
        if e.get("action") == action
    ]


def _docker(*args: str) -> None:
    proc = subprocess.run(["docker", *args], capture_output=True, text=True, timeout=120)
    assert proc.returncode == 0, f"docker {' '.join(args)} failed: {proc.stderr}"
