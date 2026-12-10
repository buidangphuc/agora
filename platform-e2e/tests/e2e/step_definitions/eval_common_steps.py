from __future__ import annotations

import re
import uuid

import pytest
from pytest_bdd import parsers, step, then

from tests.e2e.support import eval_ctx as ec
from tests.e2e.support import eval_stack as st

SCENARIOS = ("one_match", "many_matches", "no_match", "out_of_scope")
UUID_RE = re.compile(r"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")


@pytest.fixture
def ev(world):
    st.reset_eval_tables()
    st.clear_export()
    ctx = ec.EvalCtx(world)
    world.add_cleanup(st.reset_eval_tables)
    world.add_cleanup(st.clear_export)
    return ctx


def verdict_name(word: str) -> str:
    word = word.upper()
    return word if word.startswith("VERDICT_") else f"VERDICT_{word}"


@step(
    parsers.re(
        r'(?P<n>\d+) synthetic traces for feature "(?P<f>[^"]+)" scenario "(?P<s>[^"]+)" are snapshotted'
    )
)
def given_synthetic(ev, n, f, s):
    ev.seed(int(n), feature=f, scenario=s)


@step(parsers.re(r'(?P<n>\d+) real traces for feature "(?P<f>[^"]+)" are snapshotted'))
def given_real(ev, n, f):
    ev.seed(
        int(n),
        feature=f,
        scenario=None,
        synthetic=False,
        hmac_user=st.hmac_user_of(f"real-{uuid.uuid4().hex[:8]}"),
    )


@step(
    parsers.re(
        r'(?P<n>\d+) synthetic traces in each stratum of features "(?P<f>[^"]+)" are snapshotted'
        r'(?: except (?P<m>\d+) in stratum "(?P<sf>[^/"]+)/(?P<ss>[^"]+)")?'
    )
)
def given_strata(ev, n, f, m, sf, ss):
    seeds = []
    for feature in f.split(","):
        for scenario in SCENARIOS:
            count = int(m) if m and (feature, scenario) == (sf, ss) else int(n)
            seeds += ev.seed(count, feature=feature, scenario=scenario, wait=False)
    ev.wait_snapshotted(seeds)


@step(
    parsers.re(
        r'(?P<n>\d+) gold traces with expected verdict "(?P<v>[^"]+)" for feature "(?P<f>[^"]+)" scenario "(?P<s>[^"]+)" '
        r"are snapshotted"
    )
)
def given_gold(ev, n, v, f, s):
    ev.seed(int(n), feature=f, scenario=s, gold=v.lower(), label="GOLD")


@step(
    parsers.re(
        r'(?P<n>\d+) real traces carrying a gold verdict for feature "(?P<f>[^"]+)" are snapshotted'
    )
)
def given_real_gold(ev, n, f):
    ev.seed(int(n), feature=f, scenario=None, synthetic=False, gold="fail", label="RGOLD")


@step(parsers.re(r'"(?P<who>[^"]+)" creates batch "(?P<key>[^"]+)" with (?P<args>.+)'))
def when_create_batch(ev, who, key, args):
    res = ev.create_batch(who, key, **ec.batch_kwargs(args))
    assert res.ok, f"CreateBatch failed {res.code} {res.message}"


@step(parsers.re(r'"(?P<who>[^"]+)" tries to create a batch with (?P<args>.+)'))
def when_try_create_batch(ev, who, args):
    ev.create_batch(who, None, **ec.batch_kwargs(args))


@step(parsers.re(r'"(?P<who>[^"]+)" calls NextTask'))
def when_next_task(ev, who):
    ev.next_task(who)


@step(parsers.re(r'"(?P<who>[^"]+)" calls NextTask without a principal'))
def when_next_task_anon(ev, who):
    ev.next_task("nobody")


@step(parsers.re(r'"(?P<who>[^"]+)" drains every task of the queue as "(?P<key>[^"]+)"'))
def when_drain(ev, who, key):
    ev.drain(who, key=key)


@then("the call succeeds")
def then_ok(ev):
    assert ev.last.ok, f"expected OK, got {ev.last.code}: {ev.last.message}"


@then(parsers.re(r"the call fails with (?P<code>[A-Z_]+)"))
def then_fails(ev, code):
    assert ev.last.code == code, f"expected {code}, got {ev.last.code}: {ev.last.message}"


@then(parsers.re(r'the error message equals "(?P<msg>[^"]*)"'))
def then_message(ev, msg):
    assert ev.last.message == msg, f"error message was {ev.last.message!r}"


@then(parsers.re(r"the response carries no task and remaining (?P<n>\d+)"))
def then_no_task(ev, n):
    assert ev.last.ok, f"{ev.last.code} {ev.last.message}"
    assert not ev.last.body.get("task"), f"unexpected task {ev.last.body.get('task')}"
    assert int(ev.last.body.get("remaining", 0)) == int(n)


@then("no batch row exists")
def then_no_batch(ev):
    assert st.count("eval_batches") == 0


@then("no label is stored")
def then_no_label(ev):
    assert st.count("eval_labels") == 0
