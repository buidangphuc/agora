"""Helpers for change account-email.

Black box through the gateway (Connect JSON). Two reads go around the edge, because the local stack has no
mailbox: a SELECT on `mock_mails`, where the mock sender stores a mail, and the container logs. The erasure
check reads a data dump of both databases. Nothing is written to a store.
"""

from __future__ import annotations

import os
import re
import subprocess
import time

import httpx

from config.settings import get_settings
from src.constants import legal_versions as legal
from src.utils import data as fake
from tests.e2e.support import account_deletion_support as ad
from tests.e2e.support import handoff_support as hs
from tests.e2e.support import user_enforcement_support as ue

AUTH = f"{ue.IDENTITY}.AuthService"
GET_MY_ACCOUNT = f"{AUTH}/GetMyAccount"
SET_MY_EMAIL = f"{AUTH}/SetMyEmail"
CONFIRM_EMAIL = f"{AUTH}/ConfirmEmail"

DATABASES = ("identity_db", "notification_db")
MAIL_WAIT_S = 45.0
MAIL_CAP_WAIT_S = 90.0
TOKEN = re.compile(r"/verify-email#token=([A-Za-z0-9_-]{43})(?![A-Za-z0-9_-])")


def unique_email(prefix: str = "mail") -> str:
    return f"{fake.unique_username(prefix)}@example.com"


def register_with_email(email: str) -> dict:
    username = fake.unique_username("mail")
    password = get_settings().seed_password
    body = {"username": username, "password": password, "role": "buyer", "email": email}
    resp = ue.call(ue.REGISTER, {**body, **legal.versions()})
    assert resp.status_code == 200, f"Register failed: {resp.status_code} {resp.text[:300]}"
    user = {"username": username, "password": password, "email": email}
    user.update(ue.login(user))
    return user


def account(token: str) -> dict:
    resp = ue.call(GET_MY_ACCOUNT, {}, token)
    assert resp.status_code == 200, f"GetMyAccount: {resp.status_code} {resp.text[:300]}"
    return ue.body_of(resp)


def confirm(token: str) -> httpx.Response:
    return ue.call(CONFIRM_EMAIL, {"token": token})


def set_email_after_cap(user: dict, email: str) -> None:
    """The mail cap allows one mail per 60 s: ask again until it lets the request through."""
    body = {"email": email, "currentPassword": user["password"]}
    deadline = time.monotonic() + MAIL_CAP_WAIT_S
    while True:
        resp = ue.call(SET_MY_EMAIL, body, user["token"])
        if resp.status_code == 200:
            return
        assert ue.code_of(resp) == "resource_exhausted", f"{resp.status_code} {resp.text[:300]}"
        assert time.monotonic() < deadline, "the mail cap never let the second address through"
        time.sleep(2)


def _docker(*args: str) -> str:
    out = subprocess.run(["docker", *args], capture_output=True, text=True, timeout=120)
    assert out.returncode == 0, f"docker {args[0]} failed: {out.stderr.strip()[:300]}"
    return out.stdout


def _postgres() -> str:
    return os.getenv("POSTGRES_CONTAINER", "agora-postgres-1")


def select(database: str, sql: str) -> str:
    return _docker(
        "exec", _postgres(), "psql", "-U", "postgres", "-d", database, "-v", "ON_ERROR_STOP=1", "-At", "-c", sql,
    ).strip()  # fmt: skip


def _literal(email: str) -> str:
    assert re.fullmatch(r"[A-Za-z0-9_.@-]+", email), f"unexpected address {email!r}"
    return f"'{email}'"


def link_token(email: str) -> str:
    """The token of the newest mail to the address, as soon as the mock sender has stored it."""
    sql = f"SELECT body FROM mock_mails WHERE to_address = {_literal(email)} ORDER BY created_at DESC LIMIT 1;"

    def token() -> str:
        found = TOKEN.search(select("notification_db", sql))
        return found[1] if found else ""

    value = ue.wait_until(token, MAIL_WAIT_S)
    assert value, f"no mail with a confirmation link was stored within {MAIL_WAIT_S:.0f}s"
    return value


def databases_holding(email: str) -> list[str]:
    needles = (email.lower(), email.lower().encode().hex())
    dumps = {
        db: _docker("exec", _postgres(), "pg_dump", "-U", "postgres", "--data-only", db).lower()
        for db in DATABASES
    }
    return [db for db, dump in dumps.items() if any(n in dump for n in needles)]


def mail_rows(user_id: str) -> int:
    where = f"WHERE user_id = {ad.lit(user_id)};"
    return int(select("identity_db", f"SELECT count(*) FROM account_mails {where}")) + int(
        select("notification_db", f"SELECT count(*) FROM mock_mails {where}")
    )


def service_logs(since_epoch: float) -> dict[str, str]:
    containers = {
        "identity": ad.identity_container(),
        "notification": os.getenv("NOTIFICATION_CONTAINER", "agora-notification-1"),
    }
    logs = {name: hs.container_logs(c, since_epoch) for name, c in containers.items()}
    for name, text in logs.items():
        assert "No such container" not in text, f"cannot read the log of {containers[name]}"
    return logs
