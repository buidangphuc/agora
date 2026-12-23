from __future__ import annotations

import base64
import json

from pytest_bdd import given, then, when

from tests.e2e.step_definitions.oic_order_steps import *  # noqa: F401,F403
from tests.e2e.support import admin_vouchers_support as av
from tests.e2e.support import oic_order_support as s

FLASH = "/platform.promotion.v1.FlashSaleService"
SPONSORED = "/platform.promotion.v1.SponsoredService"


def _scopes(token: str) -> list[str]:
    payload = token.split(".")[1]
    payload += "=" * (-len(payload) % 4)
    return list(json.loads(base64.urlsafe_b64decode(payload)).get("scopes") or [])


def _admin_token(oic) -> str:
    return oic.actors["admin"].token


@given("the seeded admin for the promotion-scope checks")
def seeded_admin(oic):
    s.login_admin(oic)


@given("the seeded admin has created a platform voucher")
def admin_platform_voucher(oic):
    code = av.fresh_code("PAS")
    voucher = av.create_voucher(_admin_token(oic), code)
    oic.data["voucher"] = voucher


@when("the seeded admin calls ListCampaigns")
def admin_list(oic):
    oic.responses["last"] = s.post(oic, oic.actors["admin"], FLASH, "ListCampaigns", {})


@then("the promotion call succeeds with a campaigns list")
def list_ok(oic):
    body = s.ok(oic.responses["last"])
    assert isinstance(body.get("campaigns", []), list), body


@when("the seeded admin calls DeactivateVoucher on that voucher")
def admin_deactivate(oic):
    oic.responses["last"] = av.deactivate(_admin_token(oic), oic.data["voucher"]["id"])


@then("the promotion call succeeds")
def call_ok(oic):
    s.ok(oic.responses["last"])


@then("that voucher is inactive")
def voucher_inactive(oic):
    voucher = av.get_voucher(_admin_token(oic), oic.data["voucher"]["code"])
    assert voucher and not voucher.get("active"), voucher
