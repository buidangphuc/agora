import re
from types import SimpleNamespace

import httpx
import pytest

import tests.e2e.flows as flows
from tests.e2e.support import audit_support as aud


@pytest.fixture
def world():
    cleanups = []
    return SimpleNamespace(
        state=SimpleNamespace(extra={}), cleanups=cleanups, add_cleanup=cleanups.append
    )


@pytest.fixture
def docker_calls(monkeypatch):
    calls = []
    monkeypatch.setattr(aud, "_docker", lambda *args: calls.append(args))
    monkeypatch.setattr(aud, "_audit_container", lambda: "audit-under-test")
    monkeypatch.setattr(aud, "admin_token", lambda _world: "admin-token")
    monkeypatch.setattr(aud, "RECONNECT_GRACE_S", 0)
    monkeypatch.setattr(aud.time, "sleep", lambda _seconds: None)
    monkeypatch.setattr(flows, "wait_for_gateway", lambda _url: None)
    return calls


def _answers(monkeypatch, *responses):
    sent = []
    queue = list(responses)

    def post(url, json, headers, timeout):
        sent.append({"url": url, "json": json, "headers": headers})
        answer = queue.pop(0)
        if isinstance(answer, Exception):
            raise answer
        return answer

    monkeypatch.setattr(aud.httpx, "post", post)
    return sent, queue


def test_stop_registers_restart_and_is_idempotent(monkeypatch, world, docker_calls):
    _, queue = _answers(monkeypatch, httpx.Response(503), httpx.Response(200, json={"events": []}))

    aud.stop_audit(world)
    aud.stop_audit(world)

    assert docker_calls == [("stop", "audit-under-test")]
    assert len(world.cleanups) == 1

    world.cleanups.pop()()

    assert docker_calls == [("stop", "audit-under-test"), ("start", "audit-under-test")]
    assert queue == [], "the restart must wait until QueryAuditLog answers 200"


def test_start_audit_starts_once_and_leaves_the_cleanup_harmless(monkeypatch, world, docker_calls):
    _answers(monkeypatch, *(httpx.Response(200, json={}) for _ in range(2)))

    aud.stop_audit(world)
    aud.start_audit(world)
    world.cleanups.pop()()

    assert docker_calls == [("stop", "audit-under-test"), ("start", "audit-under-test")]


@pytest.mark.parametrize(
    "down",
    [httpx.Response(503, text="unavailable"), httpx.ConnectError("connection refused")],
    ids=["gateway answers 503", "transport error"],
)
def test_unavailable_audit_raises(monkeypatch, world, down):
    _answers(monkeypatch, down, down)

    with pytest.raises(aud.AuditUnavailable):
        aud.query_events("admin-token", target_type="order", target_id="o-1")
    with pytest.raises(aud.AuditUnavailable):
        aud.events_for(world, "order", "o-1", token="admin-token")


def test_seeded_events_are_read_back_newest_first_over_every_page(monkeypatch, world):
    sql = []

    def run(_cmd, input, **_kwargs):
        sql.append(input)
        return SimpleNamespace(returncode=0, stderr="")

    monkeypatch.setattr(aud.subprocess, "run", run)
    row = {"action": "listing.update", "target_type": "type-a", "target_id": "id-a"}
    older, newer = aud.seed_events(
        [
            {**row, "created_at": "2026-01-01T10:00:00Z"},
            {**row, "created_at": "2026-01-01T11:00:00Z"},
        ]
    )
    stored = re.findall(r"VALUES \('([^']+)'.*'type-a', 'id-a'.*'([^']+)'::timestamptz\)", sql[0])
    assert stored == [(older, "2026-01-01T10:00:00Z"), (newer, "2026-01-01T11:00:00Z")]

    sent, _ = _answers(
        monkeypatch,
        httpx.Response(200, json={"events": [{"id": newer}], "page": {"nextCursor": "1"}}),
        httpx.Response(200, json={"events": [{"id": older}], "page": {}}),
    )

    found = aud.events_for(world, "type-a", "id-a", token="admin-token")

    assert [event["id"] for event in found] == [newer, older]
    assert [call["json"]["page"].get("cursor") for call in sent] == [None, "1"]
    for call in sent:
        assert call["url"].endswith("/platform.audit.v1.AuditService/QueryAuditLog")
        assert call["headers"]["Authorization"] == "bearer admin-token"
        assert (call["json"]["targetType"], call["json"]["targetId"]) == ("type-a", "id-a")


def test_non_admin_answer_is_returned_without_events(monkeypatch):
    _answers(monkeypatch, httpx.Response(403, json={"code": "permission_denied"}))

    refused = aud.query_events("seller-token", target_type="order", target_id="o-1")

    assert refused.status_code == 403
    assert "events" not in refused.json()
