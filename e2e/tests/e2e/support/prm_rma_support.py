"""Gateway flows for payment-refund-model, return-refund-settlement (area prm-rma).

Everything goes through the public edge (Connect JSON) with real, distinct users: one seller per
scenario, distinct buyers for A-vs-B. The facts the order service emits are read off `order.events`
with a Kafka consumer that scans to the end of the topic (bytes kept verbatim); what
payment applied is read from `GetPayment` and the seller's ledger (the reference of a row
is not on the wire, so it is read with psql). Absence assertions follow a tail scan, never a
bare sleep. It reuses the plp_* helpers (one-seller listings, payment waits, ledger reads).
"""

from __future__ import annotations

import time
import uuid
from typing import Any

import httpx

from tests.e2e.support import oic_order_support as o
from tests.e2e.support import plp_stack as stack
from tests.e2e.support import plp_support as p
from tests.e2e.support.oic_order_support import Actor, OicWorld, ok, post

ORDER = o.ORDER
PAYMENT = o.PAYMENT

PENDING = "RETURN_STATUS_PENDING"
APPROVED = "RETURN_STATUS_APPROVED"
REJECTED = "RETURN_STATUS_REJECTED"
REFUNDED = "RETURN_STATUS_REFUNDED"
REFUND_NOTIFICATION = "Yêu cầu trả hàng đã được hoàn tiền"
MAX_AUTO_REFUND_WAIT_S = 180.0
SWEEP_MARGIN_S = 30.0
SRC_RETURN = "PAYMENT_REFUND_SOURCE_RETURN"
SRC_SELLER = "PAYMENT_REFUND_SOURCE_SELLER_OR_ADMIN"
PAY_PARTIAL = "PAYMENT_STATUS_PARTIALLY_REFUNDED"
PAY_REFUNDED = "PAYMENT_STATUS_REFUNDED"

RETURN_REFUNDED_TYPE = b"platform.order.v1.ReturnRefunded"
COD_MESSAGE = "order was not paid online; cash-on-delivery refunds are handled outside the system"
SETTLE_WAIT_S = p.SETTLE_WAIT_S


# ── orders ───────────────────────────────────────────────────────────────
def paid_order(w: OicWorld, amount: int = 500_000, credited: bool = True, buyer_name: str = "b1"):
    """The scenario's seller with a listing, and a buyer's order of `amount` paid online.

    Returns (order id, transaction id). When `credited` the seller's credit is observed first.
    """
    seller = p.seller_with_listing(w, amount, "L")
    b = p.buyer(w, buyer_name)
    order_id, tx_id = p.place_and_pay(w, b, "L")
    w.orders["order"] = order_id
    w.data["tx_id"] = tx_id
    w.data["amount"] = amount
    if credited:
        p.wait_rows(w, seller, p.SETTLEMENT, amount, 1)
    return order_id, tx_id


def cod_order_handed_over(w: OicWorld, amount: int = 500_000, buyer_name: str = "b1") -> str:
    """A cash-on-delivery order the seller handed over (Shipped) without any online payment."""
    seller = p.seller_with_listing(w, amount, "L")
    b = p.buyer(w, buyer_name)
    order_id = o.place_order(w, b, "L", 1)
    o.put_in_status(w, order_id, b, seller, o.SHIPPED)
    w.orders["order"] = order_id
    w.data["amount"] = amount
    return order_id


# ── returns ──────────────────────────────────────────────────────────────
def ship_if_paid(w: OicWorld, buyer: Actor, order_id: str) -> None:
    """order-receipt-completion: a return is accepted only on a shipped (or recently completed)
    order, so a paid order is handed over by its seller first."""
    seller = w.actors.get("seller")
    if seller is not None and o.order_status(w, buyer, order_id) == o.PAID:
        ok(post(w, seller, ORDER, "UpdateOrderStatus", {"id": order_id, "status": o.SHIPPED}))


def request_return(
    w: OicWorld, buyer: Actor, order_id: str, amount: int | None, reason: str | None = None
) -> httpx.Response:
    ship_if_paid(w, buyer, order_id)
    body: dict[str, Any] = {"orderId": order_id, "reason": reason or f"e2e-{uuid.uuid4().hex[:8]}"}
    if amount is not None:
        body["refundAmount"] = amount
    return post(w, buyer, ORDER, "CreateReturnRequest", body)


def new_return(
    w: OicWorld, buyer: Actor, order_id: str, amount: int, reason: str | None = None
) -> dict:
    return ok(request_return(w, buyer, order_id, amount, reason)).get("returnRequest", {})


def set_return_status(w: OicWorld, actor: Actor, return_id: str, status: str) -> httpx.Response:
    return post(w, actor, ORDER, "UpdateReturnStatus", {"id": return_id, "status": status})


def get_return(w: OicWorld, actor: Actor, return_id: str) -> dict:
    return ok(post(w, actor, ORDER, "GetReturnRequest", {"id": return_id})).get("returnRequest", {})


def return_status(w: OicWorld, actor: Actor, return_id: str) -> str:
    return get_return(w, actor, return_id).get("status", "")


def wait_auto_refund(w: OicWorld, actor: Actor, return_id: str) -> None:
    """Poll an approved return until the system refunds it, never before its stated deadline."""
    ret = get_return(w, actor, return_id)
    assert ret.get("status") == APPROVED and ret.get("autoRefundAt"), ret
    due = p.parse_ts(ret["autoRefundAt"]).timestamp()
    left = due - time.time()
    assert left <= MAX_AUTO_REFUND_WAIT_S, (
        f"the refund deadline is {left:.0f}s away: run the stack with compose/standing.yaml "
        "(RETURN_AUTO_REFUND_AFTER)"
    )
    while time.time() < due + SWEEP_MARGIN_S:
        ret = get_return(w, actor, return_id)
        if ret.get("status") != APPROVED:
            assert time.time() >= due - 1, f"moved before its deadline: {ret}"
            assert not ret.get("autoRefundAt"), ret
            return
        time.sleep(1)
    raise AssertionError(f"the return is still approved after its refund deadline: {ret}")


def list_returns(w: OicWorld, actor: Actor, order_id: str) -> httpx.Response:
    return post(w, actor, ORDER, "ListOrderReturns", {"orderId": order_id})


def approve(w: OicWorld, seller: Actor, return_id: str) -> None:
    ok(set_return_status(w, seller, return_id, APPROVED))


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


def seller_refund(
    w: OicWorld, seller: Actor, tx_id: str, amount: int, refund_id: str | None = None
) -> httpx.Response:
    """The order's seller refunds `amount` of the payment directly (explicit refund id)."""
    return post(
        w,
        seller,
        PAYMENT,
        "RefundPayment",
        {
            "paymentId": tx_id,
            "amount": amount,
            "reason": "e2e direct refund",
            "refundId": refund_id or f"e2e-{uuid.uuid4().hex[:12]}",
        },
    )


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
    """The seller's REFUND_DEDUCTION rows with their reference (psql: it is not on the wire)."""
    rows = stack.psql_rows(
        "SELECT id, amount, COALESCE(reference_id, '') FROM wallet_ledger "
        f"WHERE seller_id = {stack.sql_lit(seller.user_id)} AND type = {stack.sql_lit(p.DEDUCTION)} "
        "ORDER BY created_at, id"
    )
    return [{"id": r[0], "amount": int(r[1]), "reference": r[2]} for r in rows]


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


def return_facts(return_id: str, tail_s: float = 0.0) -> list[dict]:
    """The ReturnRefunded records of `return_id` on order.events."""
    return [
        r
        for r in scan(stack.ORDER_EVENTS_TOPIC, return_id.encode(), tail_s)
        if RETURN_REFUNDED_TYPE in r["value"]
    ]


def wait_fact(return_id: str, timeout: float = 40.0) -> list[dict]:
    """Poll until the fact is on order.events, then read on for a duplicate."""
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if return_facts(return_id):
            return return_facts(return_id, tail_s=3.0)
        time.sleep(1)
    return []


def dlq_records(needle: str, tail_s: float = 0.0) -> list[dict]:
    return scan(stack.DLQ_TOPIC, needle.encode(), tail_s)


# ── hand-built ReturnRefunded (DLQ scenario) ─────────────────────────────
def _varint(n: int) -> bytes:
    out = bytearray()
    while True:
        b = n & 0x7F
        n >>= 7
        if n:
            out.append(b | 0x80)
        else:
            out.append(b)
            return bytes(out)
