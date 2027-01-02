"""Gateway flows for engagement-dispute-escalation (initiative q6-trust-enforcement).

Black box through the public edge with real, distinct users. The returns come from the prm_rma
helpers and the audit trail is read with QueryAuditLog as admin. Timers come from compose/standing.yaml (auto-complete 12s after delivery, return window 20s).
"""

from __future__ import annotations

import logging
import time
from typing import Any

import httpx

from tests.e2e.support import audit_support as aud
from tests.e2e.support import oic_order_support as o
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_rma_support as r
from tests.e2e.support.oic_order_support import Actor, OicWorld, ok, post

ENGAGEMENT = "/platform.engagement.v1.EngagementService"
OPEN = "DISPUTE_STATUS_OPEN"
INVESTIGATING = "DISPUTE_STATUS_INVESTIGATING"
RESOLVED = "DISPUTE_STATUS_RESOLVED"
REJECTED = "DISPUTE_STATUS_REJECTED"
BUYER_FAVOUR = "DISPUTE_RULING_BUYER_FAVOUR"
RULING_UNSPECIFIED = "DISPUTE_RULING_UNSPECIFIED"
LOGGER = logging.getLogger(__name__)
OPENED: list[str] = []


def parties(w: OicWorld) -> None:
    p.seller_with_listing(w, 500_000, "L")
    p.buyer(w, "buyer")


def order_with_return(w: OicWorld, order: str, state: str, ret: str) -> tuple[str, str]:
    """A shipped COD order of the scenario's seller with one return in `state`.

    Everything runs back to back: a rejected return escalates only while the order is shipped or
    inside the 20 s return window that follows the auto-complete, which comes 12 s after delivery.
    """
    seller, buyer = w.actors["seller"], w.actors["buyer"]
    order_id = o.place_order(w, buyer, "L", 1)
    o.put_in_status(w, order_id, buyer, seller, o.SHIPPED)
    return_id = r.new_return(w, buyer, order_id, 100_000).get("id", "")
    assert return_id, "CreateReturnRequest returned no return id"
    target = {"rejected": r.REJECT, "approved": r.APPROVE}[state]
    ok(r.decide_return(w, seller, return_id, target))
    w.orders[order] = order_id
    w.data.setdefault("returns", {})[ret] = return_id
    return order_id, return_id


def remember(dispute_id: str) -> None:
    OPENED.append(dispute_id)


def remember_order_disputes(
    w: OicWorld, actor: Actor, order_id: str, timeout: float = 30.0
) -> list[dict]:
    body = {"orderId": order_id}
    deadline = time.monotonic() + timeout
    while True:
        found = ok(post(w, actor, ENGAGEMENT, "ListOrderDisputes", body)).get("disputes", [])
        if found or time.monotonic() >= deadline:
            break
        time.sleep(1)
    for dispute in found:
        remember(dispute["id"])
    return found


def create_dispute(
    w: OicWorld, actor: Actor | None, order_id: str, return_id: str
) -> httpx.Response:
    body: dict[str, Any] = {
        "orderId": order_id,
        "reasonCode": "DISPUTE_REASON_OTHER",
        "reason": "e2e dispute escalation",
        "evidenceUrls": [],
    }
    if return_id:
        body["returnId"] = return_id
    resp = post(w, actor, ENGAGEMENT, "CreateDispute", body)
    if resp.status_code == 200:
        remember(resp.json()["dispute"]["id"])
    return resp


def admin(w: OicWorld) -> Actor:
    return w.actors.get("admin") or o.login_admin(w)


def resolve(
    w: OicWorld,
    actor: Actor | None,
    dispute_id: str,
    status: str,
    ruling: str = "",
    awarded: int | None = None,
) -> httpx.Response:
    body: dict[str, Any] = {
        "disputeId": dispute_id,
        "status": status,
        "resolution": f"e2e {status}",
    }
    if ruling:
        body["ruling"] = ruling
    if ruling == BUYER_FAVOUR:
        if awarded is None:
            awarded = int(get_dispute(w, actor, dispute_id)["awardLimit"])
        body["awardedValue"] = awarded
    return post(w, actor, ENGAGEMENT, "ResolveDispute", body)


def get_dispute(w: OicWorld, actor: Actor, dispute_id: str) -> dict:
    return ok(post(w, actor, ENGAGEMENT, "GetDispute", {"disputeId": dispute_id})).get(
        "dispute", {}
    )


def audit_events(w: OicWorld, dispute_id: str) -> list[dict]:
    token = admin(w).token
    resp = aud.query_events(
        token, target_type="dispute", target_id=dispute_id, action="dispute.resolve"
    )
    assert resp.status_code == 200, f"QueryAuditLog {resp.status_code}: {resp.text}"
    return [e for e in resp.json().get("events", []) if e.get("action") == "dispute.resolve"]


def end_opened_disputes() -> None:
    ids = list(dict.fromkeys(OPENED))
    OPENED.clear()
    if not ids:
        return
    w = OicWorld()
    failures: list[str] = []
    for dispute_id in ids:
        try:
            staff = admin(w)
            if get_dispute(w, staff, dispute_id).get("status") in (OPEN, INVESTIGATING):
                ok(resolve(w, staff, dispute_id, REJECTED))
        except Exception as failure:
            failures.append(type(failure).__name__)
    if failures:
        kinds = ", ".join(sorted(set(failures)))
        LOGGER.warning("%d disputes may be left open: %s", len(failures), kinds)
