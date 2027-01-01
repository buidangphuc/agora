"""Gateway flows for payment-refund-model, return-refund-settlement (area prm-rma).

Everything goes through the public edge (Connect JSON) with real, distinct users: one seller per
scenario, distinct buyers for A-vs-B. What
payment applied is read from `GetPayment` and the seller's ledger. It reuses the plp_* helpers (one-seller listings, payment waits, ledger reads).
"""

from __future__ import annotations

import time
import uuid
from typing import Any

import httpx

from tests.e2e.support import oic_order_support as o
from tests.e2e.support import parcel_support
from tests.e2e.support import plp_stack as stack
from tests.e2e.support import plp_support as p
from tests.e2e.support.oic_order_support import Actor, OicWorld, ok, post

ORDER = o.ORDER
PAYMENT = o.PAYMENT

PENDING = "RETURN_STATUS_PENDING"
APPROVED = "RETURN_STATUS_APPROVED"
REJECTED = "RETURN_STATUS_REJECTED"
REFUND_DECIDED = "RETURN_STATUS_REFUND_DECIDED"
APPROVE = "RETURN_DECISION_APPROVE"
REJECT = "RETURN_DECISION_REJECT"
REFUND_NOW = "RETURN_DECISION_REFUND_NOW"
REJECT_OTHER = "RETURN_REJECT_REASON_OTHER"
KIND_GOODS = "RETURN_KIND_GOODS"
KIND_REFUND_ONLY = "RETURN_KIND_REFUND_ONLY"
REASON_DEFECTIVE = "RETURN_REASON_DEFECTIVE"
REASON_NOT_RECEIVED = "RETURN_REASON_NOT_RECEIVED"
REASON_DAMAGED = "RETURN_REASON_DAMAGED"
SRC_RETURN = "PAYMENT_REFUND_SOURCE_RETURN"
PAY_PARTIAL = "PAYMENT_STATUS_PARTIALLY_REFUNDED"
PAY_REFUNDED = "PAYMENT_STATUS_REFUNDED"

SETTLE_WAIT_S = p.SETTLE_WAIT_S


# ── returns ──────────────────────────────────────────────────────────────
def ship_if_paid(w: OicWorld, buyer: Actor, order_id: str) -> None:
    """order-receipt-completion: a return is accepted only on a shipped (or recently completed)
    order, so a paid order is handed over by its seller first."""
    seller = w.actors.get("seller")
    if seller is not None and o.order_status(w, buyer, order_id) == o.PAID:
        ok(post(w, seller, ORDER, "UpdateOrderStatus", {"id": order_id, "status": o.SHIPPED}))


def deliver_if_shipped(w: OicWorld, buyer: Actor, order_id: str) -> None:
    """A return is asked for after delivery."""
    order = o.get_order(w, buyer, order_id)
    if order.get("status") == o.SHIPPED and not order.get("deliveredAt"):
        parcel_support.deliver((order_id, buyer.token))


def request_return(
    w: OicWorld, buyer: Actor, order_id: str, amount: int | None, reason: str | None = None
) -> httpx.Response:
    """A claim of `amount` without goods; without an amount, a return of every line, shipping included."""
    ship_if_paid(w, buyer, order_id)
    deliver_if_shipped(w, buyer, order_id)
    if amount is None:
        claim = goods_claim(
            [(i["id"], i["quantity"]) for i in o.get_order(w, buyer, order_id)["items"]]
        )
    else:
        claim = amount_claim(amount, REASON_DAMAGED)
    return send_claim(w, buyer, order_id, claim, reason)


def request_units(w: OicWorld, buyer: Actor, order_id: str, units: int) -> httpx.Response:
    """A return of `units` of the only line of the order, as defective."""
    ship_if_paid(w, buyer, order_id)
    deliver_if_shipped(w, buyer, order_id)
    (item,) = o.get_order(w, buyer, order_id)["items"]
    return send_claim(w, buyer, order_id, goods_claim([(item["id"], units)]))


def goods_claim(lines: list[tuple[str, int]]) -> dict[str, Any]:
    return {
        "kind": KIND_GOODS,
        "reasonCode": REASON_DEFECTIVE,
        "lines": [{"orderItemId": item, "quantity": units} for item, units in lines],
    }


def amount_claim(amount: int, reason_code: str) -> dict[str, Any]:
    return {"kind": KIND_REFUND_ONLY, "reasonCode": reason_code, "refundAmount": amount}


def send_claim(
    w: OicWorld,
    buyer: Actor,
    order_id: str,
    claim: dict[str, Any],
    note: str | None = None,
) -> httpx.Response:
    body = {
        "orderId": order_id,
        "reason": note or f"e2e-{uuid.uuid4().hex[:8]}",
        "requestKey": uuid.uuid4().hex,
        **claim,
    }
    return post(w, buyer, ORDER, "CreateReturnRequest", body)


def new_return(
    w: OicWorld, buyer: Actor, order_id: str, amount: int, reason: str | None = None
) -> dict:
    return ok(request_return(w, buyer, order_id, amount, reason)).get("returnRequest", {})


def decide_return(
    w: OicWorld, actor: Actor, return_id: str, decision: str, reject_reason: str | None = None
) -> httpx.Response:
    body = {"returnId": return_id, "decision": decision}
    if decision == REJECT:
        body["rejectReason"] = reject_reason or REJECT_OTHER
    return post(w, actor, ORDER, "DecideReturn", body)


def report_cash_paid(w: OicWorld, seller: Actor, return_id: str) -> httpx.Response:
    return post(w, seller, ORDER, "ReportCashPaid", {"returnId": return_id})


def confirm_cash_received(w: OicWorld, buyer: Actor, return_id: str) -> httpx.Response:
    return post(w, buyer, ORDER, "ConfirmCashReceived", {"returnId": return_id})


def get_return(w: OicWorld, actor: Actor, return_id: str) -> dict:
    return ok(post(w, actor, ORDER, "GetReturnRequest", {"id": return_id})).get("returnRequest", {})


def return_status(w: OicWorld, actor: Actor, return_id: str) -> str:
    return get_return(w, actor, return_id).get("status", "")


def approve(w: OicWorld, seller: Actor, return_id: str) -> None:
    ok(decide_return(w, seller, return_id, APPROVE))


# ── payments ─────────────────────────────────────────────────────────────
def refunded_of(tx: dict) -> int:
    return int(tx.get("refundedAmount", 0) or 0)


def refunds_of(tx: dict, source: str | None = None) -> list[dict]:
    got = tx.get("refunds", []) or []
    return [r for r in got if source is None or r.get("source") == source]


def applied(refund: dict) -> int:
    return int(refund.get("amount", 0) or 0)


def requested(refund: dict) -> int:
    return int(refund.get("requestedAmount", 0) or 0)


def wait_refunded(
    w: OicWorld,
    actor: Actor,
    order_id: str,
    amount: int,
    status: str,
    timeout: float = SETTLE_WAIT_S,
) -> dict:
    """Poll `GetPayment` until it reads `status` with `amount` refunded; returns the payment."""
    deadline = time.monotonic() + timeout
    tx: dict = {}
    while time.monotonic() < deadline:
        try:
            tx = p.payment_of(w, actor, order_id)
        except (AssertionError, httpx.HTTPError):  # the payment service restarting
            tx = {}
        if tx.get("status") == status and refunded_of(tx) == amount:
            return tx
        time.sleep(0.5)
    raise AssertionError(
        f"payment of order {order_id} is {tx.get('status')!r} with {refunded_of(tx)} refunded, "
        f"want {status!r} with {amount}: {tx.get('refunds')}"
    )


def deductions(w: OicWorld, seller: Actor) -> list[dict]:
    """The seller's REFUND_DEDUCTION rows with their reference."""
    return [
        {"id": e["id"], "amount": int(e["amount"]), "reference": e.get("referenceId", "")}
        for e in p.rows(w, seller, p.DEDUCTION)
    ]


# ── order.events facts ───────────────────────────────────────────────────
def scan(topic: str, needle: bytes, tail_s: float = 0.0) -> list[dict]:
    """Every record on `topic` containing `needle`, read from the start to the end of the topic.

    After reaching the end that was current when the scan began, it keeps reading for `tail_s`
    so a record the relayer is about to publish is seen too. A missing topic yields [].
    """
    from confluent_kafka import OFFSET_BEGINNING, Consumer, TopicPartition

    c = Consumer(
        {
            "bootstrap.servers": stack._brokers(),
            "group.id": f"prm-e2e-{uuid.uuid4().hex}",
            "enable.auto.commit": False,
            "auto.offset.reset": "earliest",
        }
    )
    found: list[dict] = []
    try:
        meta = c.list_topics(topic, timeout=10).topics.get(topic)
        if meta is None or meta.error is not None:
            return found
        parts = [TopicPartition(topic, n, OFFSET_BEGINNING) for n in meta.partitions]
        c.assign(parts)
        ends = {}
        for tp in parts:
            _, high = c.get_watermark_offsets(tp, timeout=10)
            ends[tp.partition] = high
        pos = {tp.partition: -1 for tp in parts}
        at_end_since: float | None = None
        deadline = time.monotonic() + 120
        while time.monotonic() < deadline:
            msg = c.poll(0.5)
            if msg is not None and not msg.error():
                pos[msg.partition()] = msg.offset()
                hdrs = msg.headers() or []
                hay = [msg.key() or b"", msg.value() or b""] + [v or b"" for _, v in hdrs]
                if any(needle in h for h in hay):
                    found.append(
                        {
                            "key": msg.key() or b"",
                            "value": msg.value() or b"",
                            "headers": hdrs,
                            "offset": msg.offset(),
                        }
                    )
            if all(pos[n] + 1 >= ends[n] for n in ends):
                at_end_since = at_end_since or time.monotonic()
                if time.monotonic() - at_end_since >= tail_s:
                    break
    finally:
        c.close()
    return found
