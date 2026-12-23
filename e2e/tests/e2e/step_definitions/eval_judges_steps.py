from __future__ import annotations

import re

from pytest_bdd import parsers, step, then

from tests.e2e.support import eval_grpc as g
from tests.e2e.support import eval_langfuse as elf

from .eval_common_steps import *  # noqa: F403
from .eval_common_steps import verdict_name
from .eval_controls_steps import *  # noqa: F403
from .eval_labeling_steps import *  # noqa: F403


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


@then(
    parsers.re(
        r"the score carries a 16 hex character labeller pseudonym that is not the labeller id"
    )
)
def then_pseudonym(ev):
    pseudo = (ev.vars["score"].get("metadata") or {}).get("labeller", "")
    assert re.fullmatch(r"[0-9a-f]{16}", pseudo), pseudo
    assert all(pseudo != p.id for p in ev.principals.values())
