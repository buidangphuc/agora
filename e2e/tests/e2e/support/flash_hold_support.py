"""Flash-sale campaigns through the gateway, and what a call to promotion's internal RPCs needs.

Promotion publishes no host port, so its internal RPCs are driven with `grpcurl` from a throwaway
container on the stack network against `promotion:50061`.

Names come from the environment with the compose defaults (see `plp_stack`):

    FLASH_HOLD_PROMOTION_ADDR       gRPC address on that network (default promotion:50061)
    FLASH_HOLD_GRPCURL_IMAGE        default fullstorydev/grpcurl:latest
    FLASH_HOLD_PROTO_DIR            proto root holding platform/promotion/v1/promotion.proto
                                    (default contracts of this checkout)
    PLP_POSTGRES_CONTAINER          postgres container (promotion_db is read/backdated through psql)
"""

from __future__ import annotations

import os
import re
from datetime import UTC, datetime, timedelta
from pathlib import Path
from typing import Any

import httpx

from config.settings import get_settings
from tests.e2e.support import plp_stack as stack

PROTO_FILE = "platform/promotion/v1/promotion.proto"
GATEWAY_FLASH = "/platform.promotion.v1.FlashSaleService/"


def promotion_addr() -> str:
    return os.getenv("FLASH_HOLD_PROMOTION_ADDR", "promotion:50061")


def grpcurl_image() -> str:
    return os.getenv("FLASH_HOLD_GRPCURL_IMAGE", "fullstorydev/grpcurl:latest")


def proto_dir() -> Path:
    env = os.getenv("FLASH_HOLD_PROTO_DIR")
    if env:
        return Path(env)
    return Path(__file__).resolve().parents[4] / "contracts"


def _snake(grpc_code: str) -> str:
    """grpcurl's `PermissionDenied` -> the Connect code `permission_denied`."""
    return re.sub(r"(?<!^)(?=[A-Z])", "_", grpc_code).lower()


# ── seeding and the stock meter, through the gateway ─────────────────────
def _post(token: str | None, path: str, body: dict[str, Any]) -> httpx.Response:
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"bearer {token}"
    url = f"{get_settings().gateway_url.rstrip('/')}{path}"
    return httpx.post(url, json=body, headers=headers, timeout=30)


def seed_flash_campaign(
    token: str,
    listing_id: str,
    stock_cap: int,
    sale_price: int,
    starts_at: str | None = None,
    ends_at: str | None = None,
    per_buyer_limit: int = 0,
) -> str:
    """CreateCampaign through the gateway; the new campaign id.

    `token` is the owning seller's (or an admin's). An admin call is audited first and fails closed
    with 503 when audit is not in the stack (promotion-admin-audit), so scenarios seed as the
    listing owner, which is audit-free.
    """
    now = datetime.now(UTC)
    starts_at = starts_at or (now - timedelta(days=1)).strftime("%Y-%m-%dT%H:%M:%SZ")
    ends_at = ends_at or (now + timedelta(days=30)).strftime("%Y-%m-%dT%H:%M:%SZ")
    resp = _post(
        token,
        GATEWAY_FLASH + "CreateCampaign",
        {
            "listingId": listing_id,
            "salePrice": sale_price,
            "stockCap": stock_cap,
            "startsAt": starts_at,
            "endsAt": ends_at,
            "perBuyerLimit": per_buyer_limit,
        },
    )
    assert resp.status_code == 200, f"CreateCampaign failed {resp.status_code}: {resp.text}"
    campaign_id = (resp.json().get("campaign") or {}).get("id", "")
    assert campaign_id, f"CreateCampaign returned no campaign id: {resp.text}"
    return str(campaign_id)


def stock(campaign_id: str) -> dict[str, int]:
    """GetFlashSaleStock through the gateway: {"remaining": n, "stock_cap": n}."""
    resp = _post(None, GATEWAY_FLASH + "GetFlashSaleStock", {"campaignId": campaign_id})
    assert resp.status_code == 200, f"GetFlashSaleStock failed {resp.status_code}: {resp.text}"
    data = resp.json()
    # proto3 JSON omits zero values.
    return {
        "remaining": int(data.get("remaining", 0) or 0),
        "stock_cap": int(data.get("stockCap", data.get("stock_cap", 0)) or 0),
    }


# ── promotion_db through psql ────────────────────────────────────────────
def psql(sql: str, check: bool = True):
    """One statement in promotion_db as the superuser (rows as `a|b|c`, no headers)."""
    return stack.docker(
        "exec", stack.postgres_container(), "psql", "-U", "postgres", "-d", "promotion_db",
        "-v", "ON_ERROR_STOP=1", "-At", "-c", sql,
        check=check,
    )  # fmt: skip


def sql_lit(value: str) -> str:
    return "'" + value.replace("'", "''") + "'"
