"""Helpers for change identity-account-deletion (initiative trust-legal).

Black box through the gateway (Connect JSON). The read-only SELECT on identity_db goes around the edge.

Env: POSTGRES_CONTAINER (default agora-postgres-1), IDENTITY_CONTAINER (default agora-identity-1).
"""

from __future__ import annotations

import base64
import json
import os
import re
import subprocess
from datetime import datetime, timezone

import httpx

from tests.e2e.support import plp_stack as stack
from tests.e2e.support import user_enforcement_support as ue

PRIVACY = "/platform.identity.v1.PrivacyService"
REQUEST = f"{PRIVACY}/RequestAccountDeletion"
STATUS = f"{PRIVACY}/GetAccountDeletionStatus"
REFRESH = ue.REFRESH

DEFAULT_WINDOW_S = 48 * 3600.0
TIMESTAMP_SKEW_S = 5.0

CATEGORY_WORDS = {
    "open orders": r"order|đơn hàng|don hang",
    "open returns": r"return|trả hàng|tra hang",
    "wallet balance": r"wallet balance|số dư|so du",
    "wallet debt": r"wallet debt|đang nợ|dang no",
    "pending payouts": r"payout|rút tiền|rut tien",
}


def identity_container() -> str:
    return os.getenv("IDENTITY_CONTAINER", "agora-identity-1")


def identity_env() -> dict[str, str]:
    out = subprocess.run(
        ["docker", "inspect", "-f", "{{json .Config.Env}}", identity_container()],
        capture_output=True,
        text=True,
        timeout=30,
    )
    assert out.returncode == 0, f"cannot inspect {identity_container()}: {out.stderr.strip()[:300]}"
    env: dict[str, str] = {}
    for item in json.loads(out.stdout) or []:
        name, _, value = item.partition("=")
        env[name] = value
    return env


def configured_window_s() -> float | None:
    raw = identity_env().get("ACCOUNT_DELETION_CANCEL_WINDOW", "").strip()
    return stack.parse_go_duration(raw) if raw else None


# ── calls ────────────────────────────────────────────────────────────────────
def request_deletion(token: str | None, password: str) -> httpx.Response:
    return ue.call(REQUEST, {"password": password}, token)


def status_of(token: str | None) -> httpx.Response:
    return ue.call(STATUS, {}, token)


def status_body(token: str) -> dict:
    resp = status_of(token)
    assert (
        resp.status_code == 200
    ), f"GetAccountDeletionStatus {resp.status_code}: {resp.text[:300]}"
    return ue.body_of(resp)


def is_pending(token: str) -> bool:
    return bool(status_body(token).get("pending", False))


def erase_after_of(body: dict) -> float | None:
    value = body.get("eraseAfter") or body.get("erase_after")
    return parse_ts(value) if value else None


def parse_ts(value: str) -> float:
    base, _, rest = value.rstrip("Z").partition(".")
    frac = rest[:6].ljust(6, "0") if rest else "000000"
    dt = datetime.strptime(f"{base}.{frac}", "%Y-%m-%dT%H:%M:%S.%f").replace(tzinfo=timezone.utc)
    return dt.timestamp()


def code(resp: httpx.Response) -> str:
    """Connect error code in lower snake case ('' for a success)."""
    return ue.code_of(resp).lower() if resp.status_code >= 400 else ""


def message_of(resp: httpx.Response) -> str:
    try:
        return str(resp.json().get("message", ""))
    except ValueError:
        return resp.text


def carries_reason(resp: httpx.Response, reason: str) -> bool:
    raws = [d.get("value", "") for d in resp.json().get("details") or []]
    return any(reason.encode() in base64.b64decode(r + "=" * (-len(r) % 4)) for r in raws)


def names_category(message: str, category: str) -> bool:
    return re.search(CATEGORY_WORDS[category], message, re.I) is not None


# ── identity_db (read-only) ──────────────────────────────────────────────────
def psql(sql: str) -> str:
    res = subprocess.run(
        [
            "docker", "exec", os.getenv("POSTGRES_CONTAINER", "agora-postgres-1"),
            "psql", "-U", "postgres", "-d", "identity_db", "-v", "ON_ERROR_STOP=1", "-At", "-c", sql,
        ],
        capture_output=True,
        text=True,
        timeout=60,
    )  # fmt: skip
    assert res.returncode == 0, f"psql failed: {res.stderr.strip()[:400]}"
    return res.stdout.strip()


def lit(value: str) -> str:
    assert value.replace("-", "").replace("_", "").isalnum(), f"unexpected id {value!r}"
    return "'" + value + "'"


def user_row(user_id: str) -> dict[str, str]:
    raw = psql(
        "SELECT concat(phone, email, pending_email, display_name), status, password_hash, array_to_string(roles, ',') "
        f"FROM users WHERE id = {lit(user_id)};"
    )
    assert raw, f"no users row for {user_id}"
    personal, status, password_hash, roles = (raw.split("|") + ["", "", "", ""])[:4]
    return {"personal": personal, "status": status, "password_hash": password_hash, "roles": roles}
