from __future__ import annotations

from pytest_bdd import parsers, step, then

from tests.e2e.support import eval_grpc as g

from .eval_common_steps import *  # noqa: F403
from .eval_labeling_steps import *  # noqa: F403

STAT_FIELDS = {
    "labelerPseudonym",
    "goldAccuracy",
    "selfConsistency",
    "kappa",
    "controlSamples",
    "weight",
}


def correct_except(n: int):
    state = {"gold": 0}

    def decide(task, seed):
        if seed is not None and seed.gold_verdict:
            state["gold"] += 1
            expected = seed.gold_verdict
            wrong = state["gold"] <= n
            verdict = ("pass" if expected == "fail" else "fail") if wrong else expected
        else:
            verdict = "pass"
        return (f"VERDICT_{verdict.upper()}", "critique" if verdict == "fail" else "", "")

    return decide


def equal_except(n: int):
    first: dict[str, str] = {}
    state = {"unequal": 0}

    def decide(task, seed):
        q = task["question"]
        if q not in first:
            first[q] = "VERDICT_PASS"
            return "VERDICT_PASS", "", ""
        if state["unequal"] < n:
            state["unequal"] += 1
            return "VERDICT_FAIL", "inconsistent", ""
        return first[q], "", ""

    return decide


@step(
    parsers.re(r'"(?P<who>[^"]+)" answers every gold task correctly except (?P<n>\d+) in the queue')
)
def when_gold(ev, who, n):
    ev.drain(who, decide=correct_except(int(n)), key=f"gold-{who}")


@step(
    parsers.re(
        r'"(?P<who>[^"]+)" answers every repeated task equally except (?P<n>\d+) in the queue'
    )
)
def when_repeat(ev, who, n):
    ev.drain(who, decide=equal_except(int(n)), key=f"repeat-{who}")


@step(parsers.re(r'"(?P<who>[^"]+)" lists labeller stats with page size (?P<n>\d+)'))
def when_list_stats(ev, who, n):
    ev.call(g.ADMIN, "ListLabelerStats", {"pageSize": int(n)}, who)


@step(parsers.re(r'"(?P<who>[^"]+)" lists the next labeller stats page with page size (?P<n>\d+)'))
def when_list_next(ev, who, n):
    token = ev.last.body.get("nextPageToken", "")
    ev.call(g.ADMIN, "ListLabelerStats", {"pageSize": int(n), "pageToken": token}, who)


@then(
    parsers.re(
        r'the first task of the drained queue "(?P<key>[^"]+)" reported remaining (?P<n>\d+)'
    )
)
def then_first_remaining(ev, key, n):
    assert ev.served[key][0].remaining == int(n), ev.served[key][0].remaining


@then(parsers.re(r'the batch report of "(?P<key>[^"]+)" shows shortfall_gold (?P<n>\d+)'))
def then_shortfall_gold(ev, key, n):
    assert int(ev.report(key).get("shortfallGold", 0)) == int(n), ev.report(key)


@then(parsers.re(r'the batch report of "(?P<key>[^"]+)" shows shortfall_double (?P<n>\d+)'))
def then_shortfall_double(ev, key, n):
    assert int(ev.report(key).get("shortfallDouble", 0)) == int(n), ev.report(key)


@then(parsers.re(r'the drained queue "(?P<key>[^"]+)" served (?P<n>\d+) gold tasks'))
def then_gold_served(ev, key, n):
    gold = [s for s in ev.served[key] if s.seed and s.seed.gold_verdict]
    assert len(gold) == int(n), len(gold)


@then(
    parsers.re(
        r"exactly 1 labeller stat is listed with (?P<metric>gold_accuracy|self_consistency) (?P<v>[\d.]+) "
        r"and control_samples (?P<n>\d+)"
    )
)
def then_one_stat(ev, metric, v, n):
    stats = ev.last.body.get("stats", [])
    assert len(stats) == 1, stats
    key = {"gold_accuracy": "goldAccuracy", "self_consistency": "selfConsistency"}[metric]
    assert abs(float(stats[0][key]) - float(v)) < 1e-6, stats[0]
    assert int(stats[0]["controlSamples"]) == int(n), stats[0]


@then(parsers.re(r"the listed labeller has weight (?P<w>\d+)"))
def then_weight(ev, w):
    assert float(ev.last.body["stats"][0]["weight"]) == float(w), ev.last.body["stats"][0]


@then("the response carries a task")
def then_has_task(ev):
    assert ev.last.ok and ev.last.body.get("task"), ev.last.body


@then(
    parsers.re(
        r"the stats page holds (?P<n>\d+) stats and (?P<tok>a next page token|no next page token)"
    )
)
def then_stats_page(ev, n, tok):
    assert ev.last.ok, f"{ev.last.code} {ev.last.message}"
    assert len(ev.last.body.get("stats", [])) == int(n), ev.last.body
    has_token = bool(ev.last.body.get("nextPageToken"))
    assert has_token == (tok == "a next page token"), ev.last.body


@then("every listed stat has exactly the six pinned fields and no identity")
def then_pinned(ev):
    seen = []
    token = ""
    for _ in range(5):
        res = ev.call(
            g.ADMIN, "ListLabelerStats", {"pageSize": 2, "pageToken": token}, "admin-root"
        )
        assert res.ok
        seen += res.body.get("stats", [])
        token = res.body.get("nextPageToken", "")
        if not token:
            break
    assert len(seen) == 3, seen
    for stat in seen:
        assert set(stat) == STAT_FIELDS, set(stat)
        assert len(stat["labelerPseudonym"]) == 16, stat
    for ident in (p.id for p in ev.principals.values()):
        assert all(ident not in str(stat) for stat in seen), f"stat leaks {ident}"
