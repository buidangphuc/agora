"""identity-legal-consent: Register legal versions, PrivacyService consent ledger, boot validation.

Black box through the gateway (Connect JSON). Exceptions that cannot go through the edge:
the service-principal call is a grpcurl call to team-identity on the stack network, the boot
scenario runs the real image with `docker run`, and the stack-level scenarios restart
team-identity with compose/legal-versions.override.yaml (restored in teardown).
"""

from __future__ import annotations

import os
import subprocess
import time
import uuid
from datetime import datetime, timezone

from pytest_bdd import given, then, when

from config.settings import get_settings
from src.constants import gateway_endpoints as ep
from src.constants import legal_versions as legal
from src.utils import data as fake
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

OVERLAY = pe.REPO_ROOT / "platform-e2e" / "compose" / "legal-versions.override.yaml"
TERMS = "CONSENT_PURPOSE_TERMS"
PRIVACY = "CONSENT_PURPOSE_PRIVACY_POLICY"
ANALYTICS = "CONSENT_PURPOSE_ANALYTICS"
MARKETING = "CONSENT_PURPOSE_MARKETING"
PERSONALIZATION = "CONSENT_PURPOSE_PERSONALIZATION"
SKEW_S = 5.0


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


def _registered_user(world: World) -> dict:
    reg = _register(world, "CURRENT", "CURRENT_PRIVACY")
    assert reg["resp"].status_code == 200, reg["resp"].text
    _x(world)["user"] = reg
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


def _record_consent(token: str | None, records: list[dict]):
    return ue.call(ep.PRIVACY_RECORD_CONSENT, {"records": records}, token)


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
@then(
    "Register succeeds and ListMyConsents for the new user returns exactly the TERMS and "
    "PRIVACY_POLICY records at the current versions"
)
def register_two_rows(world: World) -> None:
    reg = _x(world)["reg"]
    assert reg["resp"].status_code == 200, reg["resp"].text
    finished = time.time()
    rows = _all_records(reg["token"])
    assert len(rows) == 2, rows
    by_purpose = {r["purpose"]: r for r in rows}
    assert set(by_purpose) == {TERMS, PRIVACY}, rows
    assert by_purpose[TERMS]["version"] == legal.CURRENT_TERMS, rows
    assert by_purpose[PRIVACY]["version"] == legal.CURRENT_PRIVACY, rows
    for row in rows:
        assert row.get("granted") is True, row
        assert row["source"] == "register", row
        at = _ts(row["recordedAt"])
        assert reg["started"] - SKEW_S <= at <= finished + SKEW_S, (row, reg["started"], finished)


# ── Consent insert failure ───────────────────────────────────────────────────
# ── Boot validation ──────────────────────────────────────────────────────────
@when("the team-identity image is started with PRIVACY_POLICY_VERSIONS empty")
def boot_without_privacy_versions(world: World) -> None:
    name = f"e2e-legal-boot-{uuid.uuid4().hex[:8]}"
    world.add_cleanup(lambda: pe.docker("rm", "-f", name, check=False))
    env = pe.compose_env("team-identity")
    env.update(LEGAL_TERMS_VERSIONS=legal.CURRENT_TERMS, PRIVACY_POLICY_VERSIONS="")
    cmd = ["docker", "run", "--rm", "--name", name, "--network", pe.stack_network()]
    for key, value in env.items():
        cmd += ["-e", f"{key}={value}"]
    cmd.append(pe.identity_boot_image())
    try:
        _x(world)["boot"] = subprocess.run(cmd, capture_output=True, text=True, timeout=60)
    except subprocess.TimeoutExpired as exc:
        pe.docker("rm", "-f", name, check=False)
        raise AssertionError(
            f"team-identity kept running without PRIVACY_POLICY_VERSIONS: {exc.stdout}"
        ) from exc


@then("the identity process exits non-zero and its log names PRIVACY_POLICY_VERSIONS")
def boot_refused(world: World) -> None:
    proc: subprocess.CompletedProcess[str] = _x(world)["boot"]
    log = proc.stdout + proc.stderr
    assert proc.returncode != 0, f"exit 0 with empty PRIVACY_POLICY_VERSIONS:\n{log}"
    assert "PRIVACY_POLICY_VERSIONS" in log, log


# ── Changed versions stack ───────────────────────────────────────────────────
# ── RecordConsent ────────────────────────────────────────────────────────────
@given("a signed-in buyer who registered with the current versions")
def signed_in_buyer(world: World) -> None:
    _registered_user(world)
    _x(world)["baseline"] = len(_all_records(_user(world)["token"]))


@when("the buyer records ANALYTICS granted and MARKETING denied from the banner")
def record_banner(world: World) -> None:
    recs = [
        _record(ANALYTICS, True, "1", "banner"),
        _record(MARKETING, False, "1", "banner"),
    ]
    _x(world)["resp"] = _record_consent(_user(world)["token"], recs)


@then("RecordConsent succeeds and exactly 2 banner records were added for ANALYTICS and MARKETING")
def banner_rows(world: World) -> None:
    assert _x(world)["resp"].status_code == 200, _x(world)["resp"].text
    rows = _all_records(_user(world)["token"])
    new = [r for r in rows if r["source"] == "banner"]
    assert len(rows) == _x(world)["baseline"] + 2, rows
    got = {r["purpose"]: r.get("granted", False) for r in new}
    assert got == {ANALYTICS: True, MARKETING: False}, new
    assert all(r["purpose"] != PERSONALIZATION for r in rows), rows


# ── ListMyConsents ───────────────────────────────────────────────────────────


# ── Gateway ──────────────────────────────────────────────────────────────────
