# ruff: noqa: F811
"""Binds payment/reconciliation.feature (money-reconciliation)."""

from __future__ import annotations

from datetime import timedelta

from pytest_bdd import given, parsers, scenarios, then, when

from tests.e2e.flows.oic_inv_flow import poll
from tests.e2e.step_definitions.net_order_facts_steps import *  # noqa: F401,F403
from tests.e2e.step_definitions.net_order_facts_steps import nof  # noqa: F401  (fixture)
from tests.e2e.support import plp_stack as stack
from tests.e2e.support.vietnam_time import vietnam_today

scenarios("payment/reconciliation.feature")

PENDING, PAID = 1, 2


def _lines_of(order_id: str) -> list[str]:
    today = vietnam_today()
    out = stack.docker(
        "exec", stack.container_name("payment"), "/server", "reconcile",
        "-from", str(today - timedelta(days=1)), "-to", str(today),
    ).stdout  # fmt: skip
    assert "difference(s)" in out, out
    return [line for line in out.splitlines() if order_id in line]


def _set_status(order_id: str, status: int) -> None:
    quoted = order_id.replace("'", "''")
    stack.docker(
        "exec", stack.postgres_container(), "psql", "-U", "postgres", "-d", "order_db",
        "-v", "ON_ERROR_STOP=1", "-c", f"UPDATE orders SET status = {status} WHERE id = '{quoted}'",
    )  # fmt: skip


@given("the check of today lists nothing for that order")
@then("the check of today lists nothing for that order")
def nothing_listed(nof):
    order_id = nof.data["last"]
    assert poll(lambda: not _lines_of(order_id), timeout_s=60), _lines_of(order_id)


@when("that order falls back to PENDING in its database")
def falls_back(nof):
    _set_status(nof.data["last"], PENDING)


@when("that order is PAID again in its database")
def paid_again(nof):
    _set_status(nof.data["last"], PAID)


@then(parsers.parse('the check of today lists that order under "{rule}"'))
def listed_under(nof, rule):
    lines = _lines_of(nof.data["last"])
    assert any(line.startswith(rule) for line in lines), lines
