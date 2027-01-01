from __future__ import annotations

import uuid

from config.settings import get_settings
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import parcel_support
from tests.e2e.support import referral_support as rf
from tests.e2e.support.srm_support import eventually

XU = "/platform.promotion.v1.XuService"
REWARD_XU = 10_000
MAX_REWARDS = 4
BALANCE_WAIT_S = 30.0


def my_xu(w: s.OicWorld, actor: s.Actor) -> dict:
    return s.ok(s.post(w, actor, XU, "GetMyXu", {}))


def number(body: dict, key: str) -> int:
    return int(body.get(key) or 0)


def wait_balance(
    w: s.OicWorld, actor: s.Actor, want: int, timeout_s: float = BALANCE_WAIT_S
) -> None:
    def reached() -> bool:
        got = number(my_xu(w, actor), "balanceXu")
        assert got == want, f"the buyer has {got} xu"
        return True

    eventually(reached, f"a balance of {want} xu", timeout_s, 0.5)


def shipped_purchase(w: s.OicWorld, buyer: s.Actor) -> str:
    name = f"first-{uuid.uuid4().hex[:8]}"
    seller = s.register(w, name, "seller")
    s.create_listing(w, name, seller, 1, price=50000)
    order_id = s.place_order(w, buyer, name, 1)
    s.put_in_status(w, order_id, buyer, seller, s.SHIPPED)
    return order_id


def first_purchase(w: s.OicWorld, buyer: s.Actor) -> None:
    parcel_support.receive((shipped_purchase(w, buyer), buyer.token))


def earn(w: s.OicWorld, buyer: s.Actor, amount: int) -> None:
    """Give `buyer` xu the way a user gets them: invited friends who each complete a first order.

    Each friend buys in another shop, since many first orders in one shop hold the reward.
    """
    rewards, rest = divmod(amount, REWARD_XU)
    assert rest == 0 and 1 <= rewards <= MAX_REWARDS, f"{amount} xu cannot be earned by referrals"
    settings = get_settings()
    release_s = settings.return_window_s + settings.referral_sweep_s
    assert release_s <= settings.max_wait_s, (
        f"RETURN_WINDOW and REFERRAL_RELEASE_SWEEP_INTERVAL add up to {release_s:.0f}s, longer than "
        f"PLP_MAX_WAIT_S={settings.max_wait_s:.0f}s: a reward is released only after both"
    )
    code = rf.create_code(w, buyer)
    friends = [
        s.register(w, f"friend-{uuid.uuid4().hex[:8]}", "buyer", referral_code=code)
        for _ in range(rewards)
    ]
    rf.wait_invited(w, buyer, rewards)
    orders = [(shipped_purchase(w, friend), friend.token) for friend in friends]
    parcel_support.receive(*orders)
    wait_balance(w, buyer, amount, release_s + BALANCE_WAIT_S)
