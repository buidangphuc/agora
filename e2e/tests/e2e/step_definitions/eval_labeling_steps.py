from __future__ import annotations

from pytest_bdd import parsers, step, then

from .eval_common_steps import *  # noqa: F403
from .eval_common_steps import verdict_name


def questions(ev, key):
    return [s.task["question"] for s in ev.served[key]]


@step(
    parsers.re(
        r'"(?P<who>[^"]+)" submits (?P<v>PASS|FAIL) for the current task with critique "(?P<c>[^"]*)" '
        r'and edited answer "(?P<e>[^"]*)"'
    )
)
def when_submit_full(ev, who, v, c, e):
    task = ev.current[who]
    ev.vars["last_answered"] = task["taskId"]
    ev.submit(who, task["taskId"], verdict_name(v), c, e)


@then(
    parsers.re(
        r'the batch report of "(?P<key>[^"]+)" shows ordinary_done (?P<o>\d+) and controls_done (?P<c>\d+)'
    )
)
def then_report_done(ev, key, o, c):
    rep = ev.report(key)
    assert (rep.get("ordinaryDone", 0), rep.get("controlsDone", 0)) == (int(o), int(c)), rep


@then("the submit response is empty")
def then_submit_empty(ev):
    assert ev.last.body == {}, ev.last.body


@then("the new task differs from the answered one")
def then_new_task(ev):
    assert ev.last.ok and ev.last.body.get("task"), ev.last.body
    assert ev.last.body["task"]["taskId"] != ev.vars["last_answered"]
