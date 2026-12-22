from __future__ import annotations

import pytest
from pytest_bdd import parsers, step, then

from tests.e2e.support import eval_ctx as ec
from tests.e2e.support import eval_stack as st

SCENARIOS = ("one_match", "many_matches", "no_match", "out_of_scope")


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


@step(parsers.re(r'"(?P<who>[^"]+)" creates batch "(?P<key>[^"]+)" with (?P<args>.+)'))
def when_create_batch(ev, who, key, args):
    res = ev.create_batch(who, key, **ec.batch_kwargs(args))
    assert res.ok, f"CreateBatch failed {res.code} {res.message}"


@step(parsers.re(r'"(?P<who>[^"]+)" calls NextTask'))
def when_next_task(ev, who):
    ev.next_task(who)


@then("the call succeeds")
def then_ok(ev):
    assert ev.last.ok, f"expected OK, got {ev.last.code}: {ev.last.message}"
