from __future__ import annotations

import re

from pytest_bdd import parsers, step, then

from tests.e2e.support import eval_grpc as g
from tests.e2e.support import eval_langfuse as elf
from tests.e2e.support import eval_stack as st

from .eval_common_steps import *  # noqa: F403
from .eval_common_steps import verdict_name
from .eval_controls_steps import when_gold  # noqa: F401
from .eval_labeling_steps import *  # noqa: F403


def parse_table(datatable) -> list[dict]:
    head = [c.strip() for c in datatable[0]]
    return [dict(zip(head, [c.strip() for c in row], strict=True)) for row in datatable[1:]]


@step(
    parsers.re(
        r'traces judged by (?P<judges>"[^"]+"(?: and "[^"]+")*) with human verdicts are snapshotted:'
    )
)
def given_judged(ev, judges, datatable):
    names = re.findall(r'"([^"]+)"', judges)
    human: dict[str, str] = {}
    seeds = []
    for row in parse_table(datatable):
        batch = ev.seed(
            int(row["count"]),
            judge={name: row["judge"] for name in names},
            label="J",
            wait=False,
        )
        for s in batch:
            human[s.question] = row["human"]
        seeds += batch
    ev.wait_snapshotted(seeds)
    ev.vars["human"] = human
    ev.vars["judge_scores_expected"] = len(seeds) * len(names)


@step(parsers.re(r'"(?P<who>[^"]+)" labels every task with the intended human verdict'))
def when_label_intended(ev, who):
    human = ev.vars["human"]

    def decide(task, seed):
        v = human[task["question"]]
        return f"VERDICT_{v.upper()}", ("human critique" if v == "fail" else ""), ""

    ev.drain(who, decide=decide, key=f"intended-{who}")


@step(
    parsers.re(r'"(?P<who>[^"]+)" labels every task (?P<v>PASS|FAIL) with critique "(?P<c>[^"]*)"')
)
def when_label_all(ev, who, v, c):
    ev.drain(who, decide=lambda t, s: (verdict_name(v), c, ""), key=f"all-{who}")


def day_str(ev) -> str:
    return ev.day.isoformat()


def agreement(ev, who, judge, frm=None, to=None):
    body = {"fromDay": frm or day_str(ev), "toDay": to or day_str(ev), "judge": judge}
    return ev.call(g.ADMIN, "GetJudgeAgreement", body, who)


@step(
    parsers.re(
        r'"(?P<who>[^"]+)" requests the agreement of judge "(?P<j>[^"]+)" for the seeded day'
    )
)
def when_agreement_judge(ev, who, j):
    expected = int(ev.vars["judge_scores_expected"])
    st.wait_until(lambda: st.count("eval_judge_scores") >= expected, 90, 2)
    deadline_ok = st.wait_until(
        lambda: any(
            int(r.get("compared", 0)) > 0 for r in agreement(ev, who, j).body.get("rows", [])
        ),
        90,
        3,
    )
    assert deadline_ok, "agreement rows never reflected the human labels"
    agreement(ev, who, j)


@step(parsers.re(r'"(?P<who>[^"]+)" requests the agreement of all judges for the seeded day'))
def when_agreement_all(ev, who):
    expected = int(ev.vars["judge_scores_expected"])
    st.wait_until(lambda: st.count("eval_judge_scores") >= expected, 90, 2)
    st.wait_until(
        lambda: sum(int(r.get("compared", 0)) for r in agreement(ev, who, "").body.get("rows", []))
        > 0,
        90,
        3,
    )
    agreement(ev, who, "")


@step(
    parsers.re(
        r'"(?P<who>[^"]+)" requests the agreement from "(?P<a>[^"]*)" to "(?P<b>[^"]*)" for judge "(?P<j>[^"]*)"'
    )
)
def when_agreement_range(ev, who, a, b, j):
    agreement(ev, who, j, a, b)


@then(
    parsers.re(
        r"the agreement row has precision_fail (?P<p>[\d.]+) and recall_fail (?P<r>[\d.]+) with compared (?P<n>\d+)"
    )
)
def then_agreement_row(ev, p, r, n):
    rows = [row for row in ev.last.body.get("rows", []) if row["day"] == day_str(ev)]
    assert len(rows) == 1, ev.last.body
    row = rows[0]
    assert abs(float(row["precisionFail"]) - float(p)) < 0.001, row
    assert abs(float(row["recallFail"]) - float(r)) < 0.001, row
    assert int(row["compared"]) == int(n), row


@then(
    parsers.re(
        r'the report holds exactly one row for each of the judges (?P<judges>"[^"]+"(?: and "[^"]+")*) on the seeded day'
    )
)
def then_rows_per_judge(ev, judges):
    names = sorted(re.findall(r'"([^"]+)"', judges))
    got = sorted(row["judge"] for row in ev.last.body.get("rows", []) if row["day"] == day_str(ev))
    assert got == names, got


@then(
    parsers.re(
        r'within (?P<s>\d+) seconds the trace holds a CATEGORICAL score "(?P<name>[^"]+)" valued "(?P<v>[^"]+)"'
    )
)
def then_score(ev, s, name, v):
    trace = ev.seeds[0].trace_id
    got = elf.wait_scores(
        trace, lambda sc: any(x.get("name") == name for x in sc), float(s), "score missing"
    )
    score = next(x for x in got if x.get("name") == name)
    assert score.get("dataType") == "CATEGORICAL", score
    assert (score.get("stringValue") or score.get("value")) == v, score
    ev.vars["score"] = score


@then(parsers.re(r'within (?P<s>\d+) seconds the trace holds exactly one score "(?P<name>[^"]+)"'))
def then_exactly_one(ev, s, name):
    trace = ev.seeds[0].trace_id
    got = elf.wait_scores(
        trace, lambda sc: any(x.get("name") == name for x in sc), float(s), "score missing"
    )
    assert len([x for x in got if x.get("name") == name]) == 1, got
    ev.vars["score"] = got[0]


@then(
    parsers.re(
        r"the score carries a 16 hex character labeller pseudonym that is not the labeller id"
    )
)
def then_pseudonym(ev):
    pseudo = (ev.vars["score"].get("metadata") or {}).get("labeller", "")
    assert re.fullmatch(r"[0-9a-f]{16}", pseudo), pseudo
    assert all(pseudo != p.id for p in ev.principals.values())


@then("the score comment is empty")
def then_comment_empty(ev):
    assert not ev.vars["score"].get("comment"), ev.vars["score"]


@then(parsers.re(r'the critique "(?P<c>[^"]+)" is stored only in eval_db'))
def then_critique_local(ev, c):
    assert st.rows("SELECT critique FROM eval_labels") == [[c]]
    assert c not in str(elf.scores_of(ev.seeds[0].trace_id))


@step(
    parsers.re(
        r'"(?P<who>[^"]+)" answers every gold task wrongly '
        r"and labels every other task (?P<v>PASS|FAIL)"
    )
)
def when_gold_wrong_others(ev, who, v):
    def decide(task, seed):
        if seed is not None and seed.gold_verdict:
            verdict = "pass" if seed.gold_verdict == "fail" else "fail"
        else:
            verdict = v.lower()
        return f"VERDICT_{verdict.upper()}", "critique" if verdict == "fail" else "", ""

    ev.drain(who, decide=decide, key=f"gold-wrong-{who}")


def agreement_view_row(ev, judge):
    got = st.eval_ro_rows(
        "SELECT fail_precision, fail_recall, n_traces FROM eval_dash.judge_human_agreement "
        f"WHERE judge = {st.sql_lit(judge)} AND ts = {st.sql_lit(day_str(ev) + ' 00:00:00+00')}"
    )
    return got[0] if got else None


@then(
    parsers.re(
        r'within (?P<s>\d+) seconds the agreement view shows judge "(?P<j>[^"]+)" with fail_precision '
        r"(?P<p>[\d.]+), fail_recall NULL and n_traces (?P<n>\d+) on the seeded day"
    )
)
def then_view_row(ev, s, j, p, n):
    def matches():
        row = agreement_view_row(ev, j)
        return (
            row is not None
            and abs(float(row[0]) - float(p)) < 0.001
            and row[1] == ""
            and int(row[2]) == int(n)
        )

    assert st.wait_until(matches, float(s), 3), agreement_view_row(ev, j)


@then(
    parsers.re(
        r'GetJudgeAgreement for judge "(?P<j>[^"]+)" on the seeded day shows '
        r"precision_fail (?P<p>[\d.]+) and compared (?P<n>\d+)"
    )
)
def then_api_matches(ev, j, p, n):
    body = agreement(ev, "admin-root", j).body
    rows = [r for r in body.get("rows", []) if r["day"] == day_str(ev)]
    assert len(rows) == 1, rows
    assert abs(float(rows[0].get("precisionFail", 0)) - float(p)) < 0.001, rows[0]
    assert int(rows[0].get("compared", 0)) == int(n), rows[0]
