from __future__ import annotations

import time
import uuid
from datetime import datetime, timedelta, timezone

from pytest_bdd import given, parsers, then, when

from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import xu_support as xu

CONSUME_WAIT_S = 20.0
VIETNAM = timezone(timedelta(hours=7))


@given(parsers.parse('a buyer "{name}" without xu'))
def given_buyer(oic, name: str) -> None:  # noqa: F811
    actor = s.register(oic, name, "buyer")
    assert xu.number(xu.my_xu(oic, actor), "balanceXu") == 0


@when(parsers.parse('"{name}" checks in'))
def when_check_in(oic, name: str) -> None:  # noqa: F811
    xu.check_in(oic, oic.actors[name])


@when(parsers.parse('a released referral reward of {amount:d} xu for "{name}" is published twice'))
def when_reward(oic, amount: int, name: str) -> None:  # noqa: F811
    reward_id = uuid.uuid4().hex
    for _ in range(2):
        xu.publish_reward(reward_id, oic.actors[name].user_id, amount)


@then(
    parsers.parse(
        '"{name}" has {balance:d} xu, a streak of {streak:d} and an expiry date 12 months ahead'
    )
)
def then_account(oic, name: str, balance: int, streak: int) -> None:  # noqa: F811
    actor = oic.actors[name]
    deadline = time.monotonic() + CONSUME_WAIT_S
    body = xu.my_xu(oic, actor)
    while xu.number(body, "balanceXu") != balance and time.monotonic() < deadline:
        time.sleep(0.5)
        body = xu.my_xu(oic, actor)
    assert xu.number(body, "balanceXu") == balance, body
    assert xu.number(body, "streak") == streak, body
    expiry = datetime.fromisoformat(body["nextExpiryAt"].replace("Z", "+00:00"))
    ahead = expiry.astimezone(VIETNAM).date() - datetime.now(VIETNAM).date()
    assert 364 <= ahead.days <= 366, body


@then(
    parsers.parse(
        'the xu history of "{name}" shows a check-in of {check_in:d}'
        " and a referral reward of {reward:d}"
    )
)
def then_history(oic, name: str, check_in: int, reward: int) -> None:  # noqa: F811
    rows = [(e["kind"], xu.number(e, "amountXu")) for e in xu.entries(oic, oic.actors[name])]
    assert sorted(rows) == [
        ("XU_ENTRY_KIND_CHECK_IN", check_in),
        ("XU_ENTRY_KIND_REFERRAL", reward),
    ], rows
