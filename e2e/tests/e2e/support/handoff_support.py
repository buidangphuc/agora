"""Black-box helpers for the hand-off code scenarios (change identity-sso-handoff).

Everything goes through the gateway (Connect JSON), the two Next apps over HTTP, the audit
log through QueryAuditLog, and read-only SQL on identity_db for the persisted rows.
"""

from __future__ import annotations

import os
import subprocess
import time
from dataclasses import dataclass
from email.utils import parsedate_to_datetime

import httpx

from config.settings import get_settings
from tests.e2e.support import user_enforcement_support as ue

PKG = "/platform.identity.v1.AuthService"
REDEEM = f"{PKG}/RedeemHandoffCode"
REFRESH = f"{PKG}/RefreshSession"
SELLER = "HANDOFF_APP_SELLER"
BUYER = "HANDOFF_APP_BUYER"


@dataclass
class Outcome:
    status: int
    code: str
    message: str
    body: dict
    elapsed_s: float
    date: float | None

    @property
    def ok(self) -> bool:
        return self.status == 200

    @property
    def failure(self) -> tuple[int, str, str]:
        return (self.status, self.code, self.message)


def rpc(path: str, body: dict, token: str | None = None) -> Outcome:
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"bearer {token}"
    started = time.perf_counter()
    resp = httpx.post(
        f"{get_settings().gateway_url.rstrip('/')}{path}", json=body, headers=headers, timeout=20
    )
    elapsed = time.perf_counter() - started
    try:
        data = resp.json()
    except ValueError:
        data = {}
    if not isinstance(data, dict):
        data = {}
    stamp = resp.headers.get("date")
    return Outcome(
        status=resp.status_code,
        code=str(data.get("code", "")),
        message=str(data.get("message", "")),
        body=data,
        elapsed_s=elapsed,
        date=parsedate_to_datetime(stamp).timestamp() if stamp else None,
    )


def redeem(code: str, app: str = SELLER) -> Outcome:
    return rpc(REDEEM, {"code": code, "targetApp": app})


def new_user(role: str = "buyer", prefix: str = "ho") -> dict:
    return ue.register_user(role, prefix)


def refresh(refresh_token: str) -> Outcome:
    return rpc(REFRESH, {"refreshToken": refresh_token})


def _psql(sql: str) -> str:
    container = os.getenv("POSTGRES_CONTAINER", "agora-postgres-1")
    proc = subprocess.run(
        [
            "docker",
            "exec",
            "-i",
            container,
            "psql",
            "-U",
            "postgres",
            "-d",
            "identity_db",
            "-Atq",
            "-v",
            "ON_ERROR_STOP=1",
        ],
        input=sql,
        capture_output=True,
        text=True,
        timeout=30,
    )
    assert proc.returncode == 0, f"identity_db query failed: {proc.stderr.strip()[:300]}"
    return proc.stdout.strip()


def container_logs(container: str, since_epoch: float) -> str:
    proc = subprocess.run(
        ["docker", "logs", "--since", str(int(since_epoch)), container],
        capture_output=True,
        text=True,
        timeout=60,
    )
    return proc.stdout + proc.stderr
