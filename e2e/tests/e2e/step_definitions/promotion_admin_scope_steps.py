from __future__ import annotations

import base64
import json


from tests.e2e.step_definitions.oic_order_steps import *  # noqa: F401,F403

FLASH = "/platform.promotion.v1.FlashSaleService"
SPONSORED = "/platform.promotion.v1.SponsoredService"


def _scopes(token: str) -> list[str]:
    payload = token.split(".")[1]
    payload += "=" * (-len(payload) % 4)
    return list(json.loads(base64.urlsafe_b64decode(payload)).get("scopes") or [])


def _admin_token(oic) -> str:
    return oic.actors["admin"].token














