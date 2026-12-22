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


@given("team-eval is stopped")
def stop_eval(egw):
    eg.stop_container(egw, eg.eval_container())


@when(parsers.parse('"{name}" calls {methods} through the gateway'))
def named_calls(egw, name, methods):
    egw.data["calls"] = []
    for m in re.split(r",\s*|\s+and\s+", methods):
        _call(egw, name, m.strip())


@when(parsers.parse("the seeded admin calls CreateLabeler with a fresh username"))
def create_labeler(egw):
    body = {"username": eg.fresh_username()}
    egw.data["egw_username"] = body["username"]
    egw.data["egw_since"] = egw.data.get("egw_since") or eg.utc_now()
    resp = eg.call(egw, egw.actors["admin"], eg.ACCOUNT_ADMIN, "CreateLabeler", body)
    egw.responses["last"] = resp


@when("an anonymous client calls SearchListings through the gateway")
def anon_search(egw):
    egw.responses["last"] = eg.call(egw, None, eg.SEARCH, "SearchListings", {})


@then(parsers.parse("the gateway answers HTTP {status:d}"))
def status_is(egw, status):
    resp = _last(egw)
    assert resp.status_code == status, f"HTTP {resp.status_code}: {resp.text[:300]}"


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


@then(parsers.parse('the gateway container sets UPSTREAM_EVAL_ADDR to "{addr}"'))
def compose_env(egw, addr):
    env = pe.container_env(pe.gateway_container())
    assert env.get("UPSTREAM_EVAL_ADDR") == addr, env.get("UPSTREAM_EVAL_ADDR")
