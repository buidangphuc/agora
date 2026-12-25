"""Helpers for change password-reset-by-email.

Black box through the gateway (Connect JSON). The mailed link is read from `mock_mails`, where the mock
sender stores a mail, because the local stack has no mailbox. Nothing is written to a store.
"""

from __future__ import annotations

import re

import httpx

from tests.e2e.support import account_deletion_support as ad
from tests.e2e.support import account_email_support as ae
from tests.e2e.support import handoff_support as hs
from tests.e2e.support import user_enforcement_support as ue

REQUEST_RESET = f"{ae.AUTH}/RequestPasswordReset"
RESET_PASSWORD = f"{ae.AUTH}/ResetPassword"
CREATE_HANDOFF = f"{hs.PKG}/CreateHandoffCode"

TOKEN = re.compile(r"/reset-password#token=([A-Za-z0-9_-]{43})(?![A-Za-z0-9_-])")


def buyer_with_confirmed_email() -> dict:
    user = ae.register_with_email(ae.unique_email("reset"))
    resp = ae.confirm(ae.link_token(user["email"]))
    assert resp.status_code == 200, f"ConfirmEmail: {resp.status_code} {resp.text[:300]}"
    return user


def request_reset(username: str) -> httpx.Response:
    return ue.call(REQUEST_RESET, {"identifier": username})


def reset_password(token: str, new_password: str) -> httpx.Response:
    return ue.call(RESET_PASSWORD, {"token": token, "newPassword": new_password})


def _reset_mails(user_id: str) -> list[str]:
    sql = (
        "SELECT translate(body, E'\\n', ' ') FROM mock_mails "
        f"WHERE user_id = {ad.lit(user_id)} ORDER BY created_at DESC;"
    )
    return TOKEN.findall(ae.select("notification_db", sql))


def reset_token(user_id: str) -> str:
    """The token of the newest reset mail of the user, as soon as the mock sender has stored it."""
    tokens = ue.wait_until(lambda: _reset_mails(user_id), ae.MAIL_WAIT_S)
    assert tokens, f"no mail with a reset link was stored within {ae.MAIL_WAIT_S:.0f}s"
    return tokens[0]


def reset_mail_count(user_id: str) -> int:
    return len(_reset_mails(user_id))


def handoff_code(token: str) -> str:
    resp = ue.call(CREATE_HANDOFF, {"targetApp": hs.SELLER}, token)
    assert resp.status_code == 200, f"CreateHandoffCode: {resp.status_code} {resp.text[:300]}"
    return ue.body_of(resp)["code"]
