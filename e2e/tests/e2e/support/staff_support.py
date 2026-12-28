"""Gateway helpers for admin/staff_groups.feature (change staff-groups-voucher-team)."""

from __future__ import annotations

import uuid
from typing import Any

import httpx

from tests.e2e.support import admin_eval_ui_support as ui
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

STAFF = "/platform.identity.v1.StaffService/"
LIST_CAMPAIGNS = "/platform.promotion.v1.FlashSaleService/ListCampaigns"
LIST_VOUCHERS = "/platform.promotion.v1.VoucherService/ListVouchers"
RESOLVE_PAYOUT = "/platform.payment.v1.PaymentService/ResolvePayout"
VOUCHER_PERMISSIONS = ["voucher.view", "voucher.edit"]
EDIT_LABEL = "Tạo và sửa voucher"


def bag(world: World) -> dict[str, Any]:
    return world.state.extra.setdefault("staff", {})


def unique_email() -> str:
    return f"staff-{uuid.uuid4().hex[:12]}@example.com"


def unique_group_name() -> str:
    return f"Đội voucher {uuid.uuid4().hex[:8]}"


def new_password() -> str:
    return f"Pw-{uuid.uuid4().hex[:10]}"


def post(method: str, body: dict[str, Any], token: str) -> httpx.Response:
    return ue.call(f"{STAFF}{method}", body, token)


def ok(resp: httpx.Response) -> dict[str, Any]:
    assert resp.status_code == 200, f"{resp.status_code}: {resp.text[:300]}"
    return ue.body_of(resp)


def create_member_through_gateway(
    owner: str, permissions: list[str] = VOUCHER_PERMISSIONS
) -> dict[str, str]:
    name = unique_group_name()
    group = ok(post("CreateStaffGroup", {"name": name, "permissions": permissions}, owner))["group"]
    identifier = unique_email()
    created = ok(
        post(
            "CreateStaff",
            {"identifier": identifier, "displayName": "Nhân viên e2e", "groupIds": [group["id"]]},
            owner,
        )
    )
    one_time = created["oneTimePassword"]
    first = ui.login_result(identifier, one_time)
    password = new_password()
    resp = ui.change_password(first["token"], one_time, password)
    assert resp.status_code == 200, f"ChangePassword {resp.status_code}: {resp.text[:300]}"
    return {
        "user_id": created["member"]["userId"],
        "group_id": group["id"],
        "token": ui.login_result(identifier, password)["token"],
        "identifier": identifier,
        "password": password,
        "group_name": name,
    }
