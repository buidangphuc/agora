"""Steps for port-payment-ledger-integrity (area plp-pay): seller-settlement-credit and
seller-refund-deduction.

Black box through the gateway with real, distinct users (one seller and its buyers per scenario).
The ledger is read through `ListLedgerEntries` / `GetWalletBalance`; the reference of a row, the
store-constraint scenarios and the Kafka replay/DLQ scenarios go to the real stores (`psql` on
payment_db, confluent-kafka and `rpk` on the broker). "Absence" assertions never sleep blindly:
they follow a sentinel order of the same seller, whose credit proves the single ordered consumer
has applied (or parked) everything produced before it. Scenarios that stop payment, replay
Kafka records or wait out the hold window (overlay
`e2e/compose/standing.yaml`) are tagged @destructive in the features.
"""

from __future__ import annotations

import uuid

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.support import plp_stack as stack
from tests.e2e.support import plp_support as p
from tests.e2e.support.oic_order_support import (
    ORDER,
    Actor,
    OicWorld,
    code_of,
    post,
)


def any_step(pattern):
    """Register one function as a Given, When and Then step (the feature may use And)."""

    def deco(fn):
        for kind in (given, when, then):
            kind(pattern, stacklevel=2)(fn)
        return fn

    return deco


@pytest.fixture
def plp():
    w = OicWorld()
    w.data.update(paid=[], credited=[], inserted=[])
    yield w
    # remove rows a missing constraint let through
    for row_id in w.data.get("inserted", []):
        stack.psql(f"DELETE FROM wallet_ledger WHERE id = {stack.sql_lit(row_id)}", check=False)


def _actor(w: OicWorld, name: str) -> Actor:
    return w.actors[name]


def _seller(w: OicWorld) -> Actor:
    return w.actors["seller"]


def _last(w: OicWorld):
    return w.responses["last"]


def _record_paid(w: OicWorld, listing: str, price: int, order_id: str, tx_id: str) -> None:
    w.orders["order"] = order_id
    w.data["paid"].append({"listing": listing, "price": price, "order": order_id, "tx": tx_id})


def _paid(w: OicWorld, listing: str | None = None) -> dict:
    items = [e for e in w.data["paid"] if listing is None or e["listing"] == listing]
    assert items, f"no paid order recorded for listing {listing!r}"
    return items[-1]


def _price(w: OicWorld, listing: str) -> int:
    return w.listings[listing]["amount"]


# ── actors and catalogue ─────────────────────────────────────────────────
@any_step(parsers.parse('a seller with a listing "{name}" whose order pays {price:d}'))
def seller_with_listing(plp, name, price):
    p.seller_with_listing(plp, price, name)
    plp.data["balance0"] = p.balance(plp, _seller(plp))


@any_step(parsers.parse('a buyer "{name}"'))
def a_buyer(plp, name):
    p.buyer(plp, name)


# ── paying ───────────────────────────────────────────────────────────────
@any_step(parsers.parse('"{b}" pays a new order of "{listing}"'))
def pays_new_order(plp, b, listing):
    order_id, tx_id = p.place_and_pay(plp, _actor(plp, b), listing)
    _record_paid(plp, listing, _price(plp, listing), order_id, tx_id)


@any_step(parsers.parse('"{b}" pays a new order of "{listing}" and the seller is credited'))
def pays_new_order_credited(plp, b, listing):
    pays_new_order(plp, b, listing)
    price = _price(plp, listing)
    # later steps read the credit (its createdAt) from last_rows
    plp.data["last_rows"] = p.wait_rows(
        plp, _seller(plp), p.SETTLEMENT, price, plp.data["credited"].count(price) + 1
    )
    plp.data["credited"].append(price)


@any_step(parsers.parse('"{b}" has paid an order of "{listing}" and the seller is credited'))
def has_paid_credited(plp, b, listing):
    pays_new_order_credited(plp, b, listing)


@any_step(
    parsers.parse(
        '"{b}" has paid an order of "{listing}" whose credit has aged past the hold window'
    )
)
def has_paid_aged(plp, b, listing):
    price = _price(plp, listing)
    order_id = p.credit_and_age(plp, _seller(plp), _actor(plp, b), listing, price)
    _record_paid(plp, listing, price, order_id, plp.data["tx"][order_id])
    plp.data["credited"].append(price)


@any_step(parsers.parse('"{b}" calls the mock payment again for the same order'))
def mock_payment_again(plp, b):
    tx_id = _paid(plp)["tx"]
    plp.responses["last"] = p.o.settle_payment(plp, _actor(plp, b), tx_id)


@any_step("a sentinel order of the seller is credited")
def sentinel(plp):
    p.settle_sentinel(plp, _seller(plp))
    plp.data["credited"].append(p.SENTINEL_PRICE + plp.data["sentinels"])


@any_step(parsers.parse('"{b}" cancels the order'))
def cancels_order(plp, b):
    resp = post(plp, _actor(plp, b), ORDER, "CancelOrder", {"id": plp.orders["order"]})
    plp.responses["last"] = resp
    assert resp.status_code == 200, f"CancelOrder failed: {p.describe(resp)}"


# ── generic call assertions ──────────────────────────────────────────────
@then("the call succeeds")
def call_succeeds(plp):
    resp = _last(plp)
    assert resp.status_code == 200, f"expected success, got {p.describe(resp)}"


@then(parsers.parse('the call fails with "{code}"'))
def call_fails_with(plp, code):
    resp = _last(plp)
    assert code_of(resp) == code, f"expected {code}, got {p.describe(resp)}"


@then(parsers.parse('the call fails with "{code}" and the message "{message}"'))
def call_fails_with_message(plp, code, message):
    resp = _last(plp)
    assert code_of(resp) == code, f"expected {code}, got {p.describe(resp)}"
    assert p.message_of(resp) == message, f"expected message {message!r}, got {p.describe(resp)}"


@then("the call reports the order already paid")
def reports_already_paid(plp):
    resp = _last(plp)
    assert resp.status_code == 200, f"expected 200, got {p.describe(resp)}"
    body = resp.json()
    assert body.get("success") is True, body
    assert (body.get("transaction") or {}).get("status") == p.PAID, body
    assert "đã được thanh toán trước đó" in body.get("message", ""), body


# ── ledger assertions ────────────────────────────────────────────────────
@any_step(
    parsers.re(
        r"(?:within the settle window )?the seller has exactly (?P<n>\d+) (?P<type>[A-Z_]+) "
        r"entr(?:y|ies) of (?P<amount>-?\d+)(?: with status (?P<status>[A-Z]+))?"
    )
)
def seller_has_exactly(plp, n, type, amount, status):
    seller, n, amount = _seller(plp), int(n), int(amount)
    if n:
        got = p.wait_rows(plp, seller, type, amount, n)
        plp.data["last_rows"] = got
    p.quiet(plp, lambda: _exact(plp, seller, type, amount, n))
    if status:
        bad = [e for e in p.rows(plp, seller, type, amount) if e.get("status") != status]
        assert not bad, f"entries not {status}: {bad}"


def _exact(w: OicWorld, seller: Actor, type_: str, amount: int, n: int) -> None:
    got = p.rows(w, seller, type_, amount)
    assert (
        len(got) == n
    ), f"seller has {len(got)} {type_} of {amount}, want {n}: {p.ledger(w, seller)}"


@then(parsers.parse("the seller's balance is {amount:d}"))
def balance_is(plp, amount):
    p.wait_balance(plp, _seller(plp), amount)


@then(parsers.parse("the seller's balance grew by {amount:d}"))
def balance_grew(plp, amount):
    p.wait_balance(plp, _seller(plp), plp.data["balance0"] + amount)


@then("that entry references the payment transaction of the order")
def entry_references_payment(plp):
    entry = plp.data["last_rows"][-1]
    proc = stack.psql(
        f"SELECT reference_id FROM wallet_ledger WHERE id = {stack.sql_lit(entry['id'])}",
        check=False,
    )
    assert proc.returncode == 0, f"wallet_ledger has no reference_id: {proc.stderr.strip()[:300]}"
    assert proc.stdout.strip() == _paid(plp)["tx"], (
        f"credit references {proc.stdout.strip()!r}, want the payment transaction "
        f"{_paid(plp)['tx']!r}"
    )


# ── store scenarios (psql into payment_db) ───────────────────────────────
def _insert(w: OicWorld, type_: str, amount: int, reference: str | None) -> None:
    seller = _seller(w)
    row_id = str(uuid.uuid4())
    w.data["balance_before_insert"] = p.balance(w, seller)
    cols = ["id", "seller_id", "type", "amount", "status"]
    vals = [row_id, seller.user_id, type_, str(amount), "COMPLETED"]
    if reference is not None:
        cols.append("reference_id")
        vals.append(reference)
    literals = ", ".join(
        v if c == "amount" else stack.sql_lit(v) for c, v in zip(cols, vals, strict=True)
    )
    proc = stack.psql(
        f"INSERT INTO wallet_ledger ({', '.join(cols)}) VALUES ({literals})", check=False
    )
    if proc.returncode == 0:
        w.data["inserted"].append(row_id)
    w.data["insert"] = proc
