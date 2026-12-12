"""Steps for ai/eval_l1.feature (change eval-l1-synthetic)."""

from __future__ import annotations

import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.support import eval_service_principals as sp
from tests.e2e.support import eval_stack as st
from tests.e2e.support.world import World


class L1State:
    def __init__(self) -> None:
        self.commit = ""
        self.suite = ""
        self.run = None
        self.summary: dict = {}
        self.last = None
        self.run_id = ""


@pytest.fixture
def l1(world: World) -> L1State:
    st.reset_eval_tables()
    world.add_cleanup(st.reset_eval_tables)
    return L1State()


@given("the eval run history is empty")
def history_empty(l1: L1State) -> None:
    assert st.count("eval_l1_runs") == 0


@when("the L1 suite runs in team-ai with a fresh commit and suite name against team-eval")
def run_suite(l1: L1State) -> None:
    l1.commit = sp.unique("e2e-commit")
    l1.suite = sp.unique("e2e-l1")
    l1.run = sp.run_l1_suite(l1.commit, l1.suite)
    l1.summary = sp.summary_of(l1.run.stdout)


@then("the L1 run exits with code 0 or 1")
def exit_code(l1: L1State) -> None:
    assert l1.run.returncode in (0, 1), f"run_eval exit {l1.run.returncode}: {l1.run.stderr[-600:]}"


@then("team-eval stores exactly one run for that commit and suite")
def one_run(l1: L1State) -> None:
    ids = st.wait_until(
        lambda: st.rows(
            "SELECT DISTINCT run_id FROM eval_l1_runs "
            f"WHERE commit_sha = {st.sql_lit(l1.commit)} AND suite = {st.sql_lit(l1.suite)}"
        ),
        30,
        2,
    )
    assert ids and len(ids) == 1, f"stored runs: {ids}, wanted exactly one for the commit and suite"
    l1.run_id = ids[0][0]
    assert st.count("eval_l1_runs", "true") > 0
    assert (
        int(st.scalar("SELECT count(DISTINCT run_id) FROM eval_l1_runs")) == 1
    ), "the run was posted more than once"


@then("the stored run has one row for each of the 5 assistant features")
def five_features(l1: L1State) -> None:
    got = sorted(
        r[0]
        for r in st.rows(f"SELECT feature FROM eval_l1_runs WHERE run_id = {st.sql_lit(l1.run_id)}")
    )
    assert got == sorted(sp.FEATURES), got


@then("every stored row holds the passed and scored counters printed by the run")
def counters(l1: L1State) -> None:
    rows = st.rows(
        "SELECT feature, passed, total FROM eval_l1_runs "
        f"WHERE run_id = {st.sql_lit(l1.run_id)} ORDER BY feature"
    )
    printed = l1.summary["features"]
    for feature, passed, total in rows:
        want = printed[feature]
        assert (int(passed), int(total)) == (
            int(want["passed"]),
            int(want["scored"]),
        ), f"{feature}: stored {passed}/{total}, printed {want['passed']}/{want['scored']}"


@when(parsers.parse('"{caller}" records an L1 run through RecordEvalRun'))
def record_as(l1: L1State, caller: str) -> None:
    results = [{"feature": "price", "passed": 18, "total": 20, "toleratedFailureRate": 0.1}]
    l1.last = sp.record_eval_run(
        sp.named(caller), sp.unique("e2e-run"), "abc123", "assistant_l1", results
    )


@then(parsers.parse("the L1 record call fails with {code}"))
def record_fails(l1: L1State, code: str) -> None:
    assert l1.last.code == code, f"expected {code}, got {l1.last.code}: {l1.last.message}"


@then("the eval run history is still empty")
def history_still_empty(l1: L1State) -> None:
    assert st.count("eval_l1_runs") == 0
