"""Staff moves of a parcel through the gateway, so that an order is delivered as on a real day.

Only the buyer or the timer completes an order, and only after its parcel was delivered
(change order-follows-parcel). The calls go through ``user_enforcement_support.call``, so every
kind of world can use them.
"""

from __future__ import annotations

import time
import uuid

from tests.e2e.support import user_enforcement_support as ue

LOGISTICS = "/platform.logistics.v1.LogisticsService"
ORDER = "/platform.order.v1.OrderService"
TO_BUYER = "PARCEL_DIRECTION_TO_BUYER"
DELIVERED = "PARCEL_STATE_DELIVERED"
OUT = "PARCEL_STATE_OUT_FOR_DELIVERY"
FAILED = "PARCEL_STATE_DELIVERY_FAILED"
RETURNING = "PARCEL_STATE_RETURNING"
RETURNED = "PARCEL_STATE_RETURNED"
TOWARDS_DOOR = (DELIVERED, OUT, "PARCEL_STATE_IN_TRANSIT", "PARCEL_STATE_PICKED_UP")
NO_ANSWER = "PARCEL_REASON_NO_ANSWER"
ATTEMPTS = 3
MAX_MOVES = 50
WAIT_S = 45.0
POLL_S = 0.5
TOKEN_AGE_S = 30 * 60

_staff: dict = {}


def staff_token() -> str:
    """Token of one staff member with shipment.view and shipment.edit, made once per process."""
    from src.utils import get_test_data_manager
    from tests.e2e.support import admin_eval_ui_support as ui
    from tests.e2e.support import staff_support as st

    if not _staff:
        admin = get_test_data_manager().get_user_by_role("admin")
        owner = ui.login_result(admin.username, admin.password)["token"]
        member = st.create_member_through_gateway(owner, ["shipment.view", "shipment.edit"])
        _staff.update(member, signed_in=time.monotonic())
    elif time.monotonic() - _staff["signed_in"] > TOKEN_AGE_S:
        token = ui.login_result(_staff["identifier"], _staff["password"])["token"]
        _staff.update(token=token, signed_in=time.monotonic())
    return _staff["token"]


def _ok(path: str, body: dict, token: str) -> dict:
    resp = ue.call(path, body, token)
    assert resp.status_code == 200, f"{path}: {resp.status_code} {resp.text[:300]}"
    return ue.body_of(resp)


def parcel_of(order_id: str) -> dict:
    """The parcel of `order_id` that goes to the buyer; it appears shortly after the hand-over."""
    deadline = time.monotonic() + WAIT_S
    while True:
        answer = _ok(f"{LOGISTICS}/ListParcels", {"search": order_id}, staff_token())
        for parcel in answer.get("parcels", []):
            if parcel.get("direction") == TO_BUYER:
                return parcel
        assert time.monotonic() < deadline, f"no parcel of order {order_id} after {WAIT_S:.0f}s"
        time.sleep(POLL_S)


def move(steps: list[tuple[dict, str, str]]) -> list[dict]:
    """Move parcels, each step `(parcel, to_state, reason)`; returns the parcels after the move."""
    moved: list[dict] = []
    for start in range(0, len(steps), MAX_MOVES):
        moves = []
        for parcel, to_state, reason in steps[start : start + MAX_MOVES]:
            body = {
                "code": parcel["code"],
                "toState": to_state,
                "expectedVersion": parcel["version"],
                "requestKey": str(uuid.uuid4()),
            }
            if reason:
                body["reason"] = reason
            moves.append(body)
        answer = _ok(f"{LOGISTICS}/MoveParcels", {"moves": moves}, staff_token())
        results = answer.get("results", [])
        assert len(results) == len(moves), f"{len(moves)} moves, results {results}"
        for body, result in zip(moves, results, strict=True):
            assert "parcel" in result, (
                f"{body['code']} to {body['toState']} refused: {result.get('refusal')}"
            )
            moved.append(result["parcel"])
    return moved


def _advance(parcels: list[dict], targets: tuple[str, ...], goal: str) -> list[dict]:
    """Move all parcels together, round by round, until each is in `goal`."""
    while waiting := [i for i, p in enumerate(parcels) if p["state"] != goal]:
        steps = []
        for i in waiting:
            allowed = parcels[i].get("allowedMoves", [])
            to_state = next((t for t in targets if t in allowed), None)
            assert to_state, f"parcel {parcels[i]['code']} cannot reach {goal}: {parcels[i]}"
            steps.append((parcels[i], to_state, ""))
        for i, parcel in zip(waiting, move(steps), strict=True):
            parcels[i] = parcel
    return parcels


def _order(order_id: str, token: str) -> dict:
    return _ok(f"{ORDER}/GetOrder", {"id": order_id}, token).get("order", {})


def deliver(*orders: tuple[str, str]) -> None:
    """Deliver the parcels of shipped orders, each `(order_id, token of the buyer or seller)`."""
    _advance([parcel_of(order_id) for order_id, _ in orders], TOWARDS_DOOR, DELIVERED)
    for order_id, token in orders:
        deadline = time.monotonic() + WAIT_S
        while not _order(order_id, token).get("deliveredAt"):
            assert time.monotonic() < deadline, f"order {order_id} has no deliveredAt"
            time.sleep(POLL_S)


def receive(*orders: tuple[str, str]) -> None:
    """Deliver shipped orders and confirm receipt, each `(order_id, token of the buyer)`."""
    deliver(*orders)
    for order_id, token in orders:
        resp = ue.call(f"{ORDER}/ConfirmReceipt", {"id": order_id}, token)
        if resp.status_code != 200:
            status = _order(order_id, token).get("status")
            assert status == "ORDER_STATUS_COMPLETED", (
                f"ConfirmReceipt of {order_id} ({status}): {resp.status_code} {resp.text[:300]}"
            )


def send_back(order_id: str) -> None:
    """Fail every delivery attempt of a shipped order and bring its parcel back to the shop."""
    parcel = _advance([parcel_of(order_id)], TOWARDS_DOOR[1:], OUT)[0]
    for attempt in range(ATTEMPTS):
        parcel = move([(parcel, FAILED, NO_ANSWER)])[0]
        if attempt < ATTEMPTS - 1:
            parcel = move([(parcel, OUT, "")])[0]
    parcel = move([(parcel, RETURNING, "")])[0]
    move([(parcel, RETURNED, "")])
