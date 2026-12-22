from __future__ import annotations

import json
import os
import re
import time
import uuid
from pathlib import Path
from typing import Any

from tests.e2e.support import account_deletion_support as ad
from tests.e2e.support import audit_support as aud
from tests.e2e.support import plp_stack as stack
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

ACCOUNT_ADMIN = "platform.identity.v1.AccountAdminService"
CONSENT_LOOKUP = "platform.identity.v1.ConsentLookupService"
PROTO_FILE = "platform/identity/v1/identity.proto"

Principal = tuple[str, str, str]

SERVICE_PRINCIPALS: dict[str, Principal] = {
    "service-team-eval": ("service-team-eval", "service", "consent.read"),
    "service-team-ai": ("service-team-ai", "service", "eval.run"),
    "service-team-notification": ("service-team-notification", "service", "notification.send"),
}


def proto_dir() -> Path:
    env = os.getenv("LABELER_PROTO_DIR")
    if env:
        return Path(env)
    return Path(__file__).resolve().parents[4] / "platform-core" / "packages" / "proto"


def identity_addr() -> str:
    return os.getenv("IDENTITY_ADDR", "team-identity-svc:50053")


def _snake(grpc_code: str) -> str:
    return re.sub(r"(?<!^)(?=[A-Z])", "_", grpc_code).lower()


def principal_of(token: str) -> Principal:
    claims = ue.claims(token)
    return (claims["sub"], "user", ",".join(claims.get("scopes", []) or []))


def scopes_of(token: str) -> list[str]:
    return list(ue.claims(token).get("scopes", []) or [])


def grpc(
    service: str, method: str, body: dict[str, Any], principal: Principal | None
) -> tuple[str, Any]:
    pdir = proto_dir()
    assert (
        pdir / PROTO_FILE
    ).is_file(), f"identity proto not found under {pdir} (LABELER_PROTO_DIR)"
    cmd = [
        "run", "--rm", "--network", stack.stack_network(), "-v", f"{pdir}:/proto:ro",
        os.getenv("ERASURE_GRPCURL_IMAGE", "fullstorydev/grpcurl:latest"),
        "-plaintext", "-emit-defaults", "-import-path", "/proto", "-proto", PROTO_FILE,
    ]  # fmt: skip
    if principal is not None:
        pid, ptype, scopes = principal
        cmd += ["-H", f"x-principal-id: {pid}", "-H", f"x-principal-type: {ptype}"]
        if scopes:
            cmd += ["-H", f"x-principal-scopes: {scopes}"]
    cmd += ["-d", json.dumps(body), identity_addr(), f"{service}/{method}"]
    proc = stack.docker(*cmd, check=False, timeout=120)
    if proc.returncode == 0:
        return "ok", json.loads(proc.stdout or "{}")
    err = (proc.stderr + proc.stdout).strip()
    m = re.search(r"Code:\s*(\w+)", err)
    return (_snake(m.group(1)) if m else f"grpcurl_exit_{proc.returncode}"), err


def create_labeler(principal: Principal | None, username: str) -> tuple[str, Any]:
    return grpc(ACCOUNT_ADMIN, "CreateLabeler", {"username": username}, principal)


def get_user_consent(
    principal: Principal | None, user_id: str, purpose: str = "CONSENT_PURPOSE_ANALYTICS"
) -> tuple[str, Any]:
    return grpc(
        CONSENT_LOOKUP, "GetUserConsent", {"userId": user_id, "purpose": purpose}, principal
    )


def fresh_username(prefix: str = "lbl") -> str:
    return f"{prefix}-{uuid.uuid4().hex[:12]}"


# ── gateway calls ────────────────────────────────────────────────────────────
def gw_login(username: str, password: str) -> dict:
    resp = ue.login_raw(username, password)
    out: dict = {"status": resp.status_code, "code": ue.code_of(resp).lower(), "resp": resp}
    if resp.status_code == 200:
        body = ue.body_of(resp)
        out.update(
            token=body.get("token", ""),
            refresh=body.get("refreshToken", ""),
            must_change=bool(
                body.get("mustChangePassword", body.get("must_change_password", False))
            ),
        )
    return out


def change_password(token: str | None, user_id: str, old: str, new: str):
    return ue.call(
        f"{ue.IDENTITY}.AuthService/ChangePassword",
        {"userId": user_id, "oldPassword": old, "newPassword": new},
        token,
    )


def connect_code(resp) -> str:
    return ue.code_of(resp).lower() if resp.status_code >= 400 else ""


def record_consent(token: str, granted: bool, purpose: str = "CONSENT_PURPOSE_ANALYTICS"):
    return ue.call(
        f"{ue.IDENTITY}.PrivacyService/RecordConsent",
        {
            "records": [
                {"purpose": purpose, "granted": granted, "version": "e2e", "source": "account"}
            ]
        },
        token,
    )


def users_by_name(admin_token: str, username: str) -> list[dict]:
    resp = ue.list_users(admin_token, username[:64])
    assert resp.status_code == 200, f"ListUsers {resp.status_code}: {resp.text[:300]}"
    return [u for u in ue.body_of(resp).get("users", []) if u.get("username") == username]


def role_names(user: dict) -> list[str]:
    return [str(r).lower() for r in user.get("roles", [])]


# ── identity_db (read-only unless noted) ─────────────────────────────────────
def labeler_row_count() -> int:
    return int(ad.psql("SELECT count(*) FROM users WHERE 'labeler' = ANY(roles);"))


def password_hash(user_id: str) -> str:
    return ad.user_row(user_id)["password_hash"]


# ── audit ────────────────────────────────────────────────────────────────────
def labeler_create_events(world: World, target_id: str | None = None) -> list[dict]:
    return aud.events_for(world, "user", target_id, action="labeler.create")


def all_labeler_create_count(world: World) -> int:
    out: list[dict] = []
    cursor = None
    token = aud.admin_token(world)
    for _ in range(1000):
        resp = aud.query_events(token, action="labeler.create", cursor=cursor)
        assert resp.status_code == 200, f"QueryAuditLog {resp.status_code}: {resp.text[:300]}"
        data = resp.json()
        out.extend(data.get("events", []))
        cursor = (data.get("page") or {}).get("nextCursor") or None
        if not cursor:
            return len(out)
    raise AssertionError("audit paging did not terminate")


# ── logs ─────────────────────────────────────────────────────────────────────


# ── identity.events: UserRegistered ──────────────────────────────────────────
class RegisteredTap:
    TOPIC = "identity.events"
    TYPE = "platform.identity.v1.UserRegistered"

    def __init__(self) -> None:
        from confluent_kafka import Consumer, TopicPartition

        self._consumer = Consumer(
            {
                "bootstrap.servers": os.getenv("KAFKA_BROKERS", "localhost:19092"),
                "group.id": f"e2e-lbl-{time.time_ns()}",
                "enable.auto.commit": False,
            }
        )
        meta = self._consumer.list_topics(self.TOPIC, timeout=15)
        assigns = []
        for p in list(meta.topics[self.TOPIC].partitions):
            _, high = self._consumer.get_watermark_offsets(
                TopicPartition(self.TOPIC, p), timeout=15
            )
            assigns.append(TopicPartition(self.TOPIC, p, high))
        self._consumer.assign(assigns)
        self.matches: list[bytes] = []

    def collect(self, user_id: str, wait_s: float) -> list[bytes]:
        needle = user_id.encode()
        deadline = time.monotonic() + wait_s
        while time.monotonic() < deadline:
            msg = self._consumer.poll(1.0)
            if msg is None or msg.error():
                continue
            raw = msg.value() or b""
            if self.TYPE.encode() in raw and (needle in raw or needle in (msg.key() or b"")):
                self.matches.append(raw)
        return self.matches

    def close(self) -> None:
        self._consumer.close()


# ── p95 recording (non-gating) ───────────────────────────────────────────────
