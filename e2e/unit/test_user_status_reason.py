"""The e2e helper sends only a status reason that SetUserStatus accepts from a caller."""

import re
from pathlib import Path

import pytest

from tests.e2e.step_definitions import test_seller_enforcement_hold as hold
from tests.e2e.support import user_enforcement_support as ue

PROTO = (
    Path(__file__).resolve().parents[2] / "contracts/platform/identity/v1/identity.proto"
).read_text()
NAMEABLE = set(re.findall(r"^\s*(USER_STATUS_REASON_\w+) =", PROTO, re.MULTILINE)) - {
    "USER_STATUS_REASON_UNSPECIFIED",
    "USER_STATUS_REASON_EMPLOYMENT_ENDED",
    "USER_STATUS_REASON_EMPLOYMENT_RESTORED",
}


@pytest.fixture
def sent(monkeypatch):
    bodies: list[dict] = []

    class _Ok:
        status_code = 200
        text = ""

    def fake_call(path, body=None, token=None):
        bodies.append(body)
        return _Ok()

    monkeypatch.setattr(ue, "call", fake_call)
    monkeypatch.setattr(ue, "admin_token", lambda world: "admin")
    return bodies


def test_every_nameable_reason_is_sent_as_its_enum_name(sent):
    for name in sorted(NAMEABLE):
        ue.set_user_status(None, "u1", "banned", name.removeprefix("USER_STATUS_REASON_").lower())
    assert [body["reason"] for body in sent] == sorted(NAMEABLE)


@pytest.mark.parametrize("reason", ["appeal_accepted", "employment_ended", "unspecified"])
def test_a_reason_no_caller_may_name_fails_in_the_helper(sent, reason):
    with pytest.raises(ValueError, match=reason):
        ue.set_user_status(None, "u1", "active", reason)
    assert sent == []


def test_seller_hold_reinstates_with_a_reason_the_rpc_accepts(sent, monkeypatch):
    monkeypatch.setattr(hold, "_seller", lambda world, who: {"user": {"id": "u1"}})
    hold.reinstate(None, "first")
    assert sent[0]["reason"] in NAMEABLE
