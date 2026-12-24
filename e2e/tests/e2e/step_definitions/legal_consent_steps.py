"""identity-legal-consent: Register legal versions, PrivacyService consent ledger, boot validation.

Black box through the gateway (Connect JSON). Exceptions that cannot go through the edge:
the service-principal call is a grpcurl call to identity on the stack network, the boot
scenario runs the real image with `docker run`, and the stack-level scenarios restart
identity with compose/legal-versions.override.yaml (restored in teardown).
"""

from __future__ import annotations

import os
import subprocess
import time
from datetime import datetime, timezone


from config.settings import get_settings
from src.constants import gateway_endpoints as ep
from src.constants import legal_versions as legal
from src.utils import data as fake
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

OVERLAY = pe.REPO_ROOT / "e2e" / "compose" / "legal-versions.override.yaml"
TERMS = "CONSENT_PURPOSE_TERMS"
PRIVACY = "CONSENT_PURPOSE_PRIVACY_POLICY"
ANALYTICS = "CONSENT_PURPOSE_ANALYTICS"
MARKETING = "CONSENT_PURPOSE_MARKETING"
PERSONALIZATION = "CONSENT_PURPOSE_PERSONALIZATION"


def _x(world: World) -> dict:
    return world.state.extra


def _version(value: str) -> str:
    return {"CURRENT": legal.CURRENT_TERMS, "CURRENT_PRIVACY": legal.CURRENT_PRIVACY}.get(
        value, value
    )


def _register(world: World, terms: str, privacy: str, extra: dict | None = None) -> dict:
    username = fake.unique_username("legal")
    body = {
        "username": username,
        "password": get_settings().seed_password,
        "role": "buyer",
        "termsVersion": _version(terms),
        "privacyVersion": _version(privacy),
    }
    body.update(extra or {})
    started = time.time()
    resp = ue.call(ep.AUTH_REGISTER, body)
    token = ue.body_of(resp).get("token", "") if resp.status_code == 200 else ""
    reg = {
        "username": username,
        "resp": resp,
        "token": token,
        "user_id": ue.user_id_of(token) if token else "",
        "started": started,
    }
    _x(world).setdefault("regs", []).append(reg)
    _x(world)["reg"] = reg
    return reg




def _user(world: World) -> dict:
    return _x(world)["user"]


def _list(token: str | None, page: dict | None = None):
    body = {"page": page} if page else {}
    return ue.call(ep.PRIVACY_LIST_MY_CONSENTS, body, token)


def _all_records(token: str, page_size: int = 100) -> list[dict]:
    out: list[dict] = []
    cursor = ""
    for _ in range(50):
        resp = _list(token, {"pageSize": page_size, "cursor": cursor})
        assert resp.status_code == 200, f"ListMyConsents {resp.status_code}: {resp.text}"
        body = ue.body_of(resp)
        out += body.get("records", [])
        cursor = (body.get("page") or {}).get("nextCursor", "")
        if not cursor:
            return out
    raise AssertionError("ListMyConsents never ended the cursor chain")


def _record(purpose: str, granted: bool, version: str, source: str, **extra) -> dict:
    return {"purpose": purpose, "granted": granted, "version": version, "source": source, **extra}




def _ts(value: str) -> float:
    base, _, rest = value.rstrip("Z").partition(".")
    frac = rest[:6].ljust(6, "0") if rest else "000000"
    dt = datetime.strptime(f"{base}.{frac}", "%Y-%m-%dT%H:%M:%S.%f").replace(tzinfo=timezone.utc)
    return dt.timestamp()


def _psql(sql: str) -> str:
    proc = subprocess.run(
        ["docker", "exec", "-i", os.getenv("POSTGRES_CONTAINER", "agora-postgres-1"),
         "psql", "-U", "postgres", "-d", "identity_db", "-v", "ON_ERROR_STOP=1", "-At"],
        input=sql, capture_output=True, text=True, timeout=60,
    )  # fmt: skip
    assert proc.returncode == 0, f"identity_db statement failed: {proc.stderr.strip()[:300]}"
    return proc.stdout.strip()


def _assert_invalid(resp, what: str) -> None:
    assert ue.code_of(resp) == "invalid_argument", f"{what}: {resp.status_code} {resp.text[:300]}"


# ── Register ─────────────────────────────────────────────────────────────────


# ── Consent insert failure ───────────────────────────────────────────────────
# ── Boot validation ──────────────────────────────────────────────────────────




# ── Changed versions stack ───────────────────────────────────────────────────
# ── RecordConsent ────────────────────────────────────────────────────────────






# ── ListMyConsents ───────────────────────────────────────────────────────────


# ── Gateway ──────────────────────────────────────────────────────────────────
