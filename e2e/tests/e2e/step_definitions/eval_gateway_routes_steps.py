from __future__ import annotations

import uuid

import pytest

from tests.e2e.support import eval_gateway_support as eg
from tests.e2e.support import eval_stack as st
from tests.e2e.support import oic_order_support as s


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
























