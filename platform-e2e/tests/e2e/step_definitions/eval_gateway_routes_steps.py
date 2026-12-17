from __future__ import annotations

import re
import uuid

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.support import eval_gateway_support as eg
from tests.e2e.support import eval_stack as st
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import pear_edge_support as pe


@pytest.fixture
def egw():
    w = s.OicWorld()
    yield w
    eg.restore_containers(w)
    traces = w.data.get("egw_traces", [])
    if traces:
        st.psql(
            "DELETE FROM eval_trace_snapshots WHERE trace_id IN ("
            + ",".join(st.sql_lit(t) for t in traces)
            + ")"
        )


def _last(w: s.OicWorld):
    return w.responses["last"]


def _snapshot_for(w, actor) -> dict:
    rid = f"egw-req-{uuid.uuid4().hex[:12]}"
    trace = f"egw-trace-{uuid.uuid4().hex[:12]}"
    st.psql(
        "INSERT INTO eval_trace_snapshots (trace_id, request_id, user_hmac) VALUES ("
        f"{st.sql_lit(trace)}, {st.sql_lit(rid)}, {st.sql_lit(st.hmac_user_of(actor.user_id))})"
    )
    w.data.setdefault("egw_traces", []).append(trace)
    return {"requestId": rid, "helpful": True}


def _call(w, who, method, headers=None, body=None):
    actor = None if who == "anonymous" else w.actors[who]
    if body is None and method == "RecordAssistantFeedback" and actor and actor.user_id:
        body = _snapshot_for(w, actor)
    resp = eg.call(
        w, actor, eg.service_of(method), method, body or eg.default_body(method), headers
    )
    w.responses["last"] = resp
    w.data.setdefault("calls", []).append(resp)
    return resp


@given("the seeded admin for the eval gateway checks")
def seeded_admin(egw):
    s.login_admin(egw)


@given("a logged-in labeler whose token carries only eval.label")
def labeler(egw):
    eg.labeler_actor(egw)


@given(parsers.parse('a logged-in {role} "{name}"'))
def registered(egw, role, name):
    s.register(egw, name, role)


@given("a gateway log marker is taken")
def log_marker(egw):
    egw.data["egw_since"] = eg.utc_now()


@given("team-eval is stopped")
def stop_eval(egw):
    eg.stop_container(egw, eg.eval_container())


@given("team-identity is stopped")
def stop_identity(egw):
    eg.stop_container(egw, eg.identity_container())


@when(parsers.parse('"{name}" calls {methods} through the gateway'))
def named_calls(egw, name, methods):
    egw.data["calls"] = []
    for m in re.split(r",\s*|\s+and\s+", methods):
        _call(egw, name, m.strip())


@when(parsers.parse('"{name}" calls {method} with the headers "{headers}"'))
def calls_with_headers(egw, name, method, headers):
    parsed = dict(pair.split("=", 1) for pair in headers.split(";"))
    egw.data["calls"] = []
    _call(egw, name, method, headers=parsed)


@when(parsers.parse('"{name}", then "{other}", calls {method} through the gateway'))
def two_callers(egw, name, other, method):
    egw.data["calls"] = []
    _call(egw, name, method)
    _call(egw, other, method)


@when(parsers.parse("the seeded admin calls CreateLabeler with a fresh username"))
def create_labeler(egw):
    body = {"username": eg.fresh_username()}
    egw.data["egw_username"] = body["username"]
    egw.data["egw_since"] = egw.data.get("egw_since") or eg.utc_now()
    resp = eg.call(egw, egw.actors["admin"], eg.ACCOUNT_ADMIN, "CreateLabeler", body)
    egw.responses["last"] = resp


@when(parsers.parse('"{name}" calls CreateLabeler with a fresh username'))
def create_labeler_as(egw, name):
    actor = None if name == "anonymous" else egw.actors[name]
    resp = eg.call(egw, actor, eg.ACCOUNT_ADMIN, "CreateLabeler", {"username": eg.fresh_username()})
    egw.responses["last"] = resp
    egw.data.setdefault("calls", []).append(resp)


@when("an anonymous client calls SearchListings through the gateway")
def anon_search(egw):
    egw.responses["last"] = eg.call(egw, None, eg.SEARCH, "SearchListings", {})


@then(parsers.parse("the gateway answers HTTP {status:d}"))
def status_is(egw, status):
    resp = _last(egw)
    assert resp.status_code == status, f"HTTP {resp.status_code}: {resp.text[:300]}"


@then(parsers.parse("the gateway answers HTTP {status:d} to every call"))
def status_every(egw, status):
    calls = egw.data["calls"]
    assert calls, "no calls were made"
    for resp in calls:
        assert resp.status_code == status, f"HTTP {resp.status_code}: {resp.text[:300]}"


@then(parsers.parse('the Connect code is "{code}"'))
def code_is(egw, code):
    assert s.code_of(_last(egw)) == code, _last(egw).text[:300]


@then(parsers.parse('every Connect code is "{code}"'))
def code_every(egw, code):
    for resp in egw.data["calls"]:
        assert s.code_of(resp) == code, resp.text[:300]


@then(parsers.parse("the call is answered with a batch id"))
def batch_id(egw):
    body = s.ok(_last(egw))
    assert body.get("batchId"), body
    egw.data["batch_id"] = body["batchId"]


@then("the batch report of that batch can be read by the seeded admin")
def batch_report(egw):
    resp = eg.call(
        egw, egw.actors["admin"], eg.EVAL_ADMIN, "GetBatchReport", {"batchId": egw.data["batch_id"]}
    )
    body = s.ok(resp)
    assert body.get("batchId") == egw.data["batch_id"], body


@then("the answer is a task envelope")
def task_envelope(egw):
    body = s.ok(_last(egw))
    assert isinstance(body, dict)
    assert set(body) <= {"task", "remaining"}, body


@then("the answer is a stored feedback acknowledgement")
def feedback_ack(egw):
    body = s.ok(_last(egw))
    assert body.get("stored") is True, body


@then(parsers.parse('the message is "{message}"'))
def message_is(egw, message):
    assert eg.message_of(_last(egw)) == message, _last(egw).text[:300]


@then(
    parsers.parse('the answer is HTTP 503 "service unavailable" or HTTP 504 "upstream timed out"')
)
def down_answer(egw):
    resp = _last(egw)
    assert (resp.status_code, eg.message_of(resp)) in {
        (503, "service unavailable"),
        (504, "upstream timed out"),
    }, f"HTTP {resp.status_code}: {resp.text[:300]}"


@then("the body contains no host, port or dial text")
def no_host_text(egw):
    text = _last(egw).text
    assert not eg.HOST_PORT_RE.search(text), text[:300]


@then("the body carries the user id and a one-time password")
def labeler_created(egw):
    body = s.ok(_last(egw))
    assert body.get("userId"), body
    assert body.get("oneTimePassword"), body
    egw.data["egw_password"] = body["oneTimePassword"]


@then("the gateway log contains neither the one-time password nor the new username")
def log_clean(egw):
    log = eg.gateway_log_since(egw.data["egw_since"])
    assert egw.data["egw_password"] not in log, "one-time password found in the gateway log"
    assert egw.data["egw_username"] not in log, "request body (username) found in the gateway log"


@then(parsers.parse('the gateway container sets UPSTREAM_EVAL_ADDR to "{addr}"'))
def compose_env(egw, addr):
    env = pe.container_env(pe.gateway_container())
    assert env.get("UPSTREAM_EVAL_ADDR") == addr, env.get("UPSTREAM_EVAL_ADDR")
