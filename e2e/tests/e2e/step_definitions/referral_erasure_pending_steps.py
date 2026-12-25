"""Steps for referral/user_erasure.feature (change engagement-side-integrity).

Reuses the referral reward world (referral_reward_steps) and the commerce erasure givens.
ListReferralRewards omits VOID rewards, so the voided row is read from referral_db.referral_rewards;
the other observations are ListReferralRewards and the referral order DLQ on the broker.
"""

from __future__ import annotations

import subprocess

from tests.e2e.support import review_order_support as ros

ORDER_DLQ = "order.events.referral.dlq"


def _stored(oic, name: str) -> list[tuple[str, str, int]]:
    sql = (
        "SELECT id, status, amount FROM referral_rewards WHERE user_id = "
        f"{ros.sql_lit(oic.actors[name].user_id)}"
    )
    res = subprocess.run(
        [
            "docker", "exec", ros.postgres_container(), "psql", "-U", "postgres",
            "-d", "referral_db", "-v", "ON_ERROR_STOP=1", "-At", "-c", sql,
        ],
        capture_output=True,
        text=True,
        timeout=90,
    )  # fmt: skip
    assert res.returncode == 0, f"psql failed: {res.stderr.strip()[:400]}"
    rows = (line.split("|") for line in res.stdout.split())
    return [(rid, status, int(amount)) for rid, status, amount in rows]
