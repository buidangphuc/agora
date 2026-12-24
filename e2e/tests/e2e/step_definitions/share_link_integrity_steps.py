"""Steps for services/share_link_user_erasure.feature (change engagement-side-integrity).

Black box through the gateway. created_by is exposed by no RPC, so the erasure scenario reads
share_links.created_by directly in referral_db and waits on the referral.erasure consumer group.
"""

from __future__ import annotations

import subprocess


from tests.e2e.support import oic_order_support as s
from tests.e2e.support import review_order_support as ros

SHARING = "/platform.sharing.v1.SharingService"
ERASURE_GROUP = "referral.erasure"




def _create(oic, actor, target_type: str, target_id: str):
    return s.post(
        oic,
        actor,
        SHARING,
        "CreateShareLink",
        {"targetType": target_type, "targetId": target_id, "utm": {"utm_source": "e2e"}},
    )


def _psql(sql: str) -> str:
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
    return res.stdout.strip()




















