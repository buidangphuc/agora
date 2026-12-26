from __future__ import annotations

import time

from pytest_bdd import given, parsers, then, when

from tests.e2e.step_definitions.oic_order_steps import oic  # noqa: F401
from tests.e2e.support import new_user_voucher_support as nu
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import referral_support as rf


@given(parsers.parse('an inviter "{name}" with a referral code for new-user vouchers'))
def given_inviter(oic, name: str) -> None:  # noqa: F811
    actor = s.register(oic, name, "buyer")
    oic.data.setdefault("nuv_codes", {})[name] = rf.create_code(oic, actor)


@when(parsers.parse('"{name}" registers through the gateway with the code of "{inviter}"'))
def when_register_with_code(oic, name: str, inviter: str) -> None:  # noqa: F811
    s.register(oic, name, "buyer", referral_code=oic.data["nuv_codes"][inviter])
    rf.wait_invited(oic, oic.actors[inviter], 1)


@then(
    parsers.parse(
        '"{name}" owns exactly one new-user voucher with discount {amount:d} within 10 seconds'
    )
)
def then_owns_one(oic, name: str, amount: int) -> None:  # noqa: F811
    actor = oic.actors[name]
    found = nu.wait_for_vouchers(oic, actor)
    nu.assert_new_user_voucher(found[0], amount)
    time.sleep(nu.QUIET_S)
    again = nu.my_vouchers(oic, actor)
    assert len(again) == 1, f"{name} lists {len(again)} vouchers: {again}"
    nu.assert_new_user_voucher(again[0], amount)
