from __future__ import annotations

import re
import uuid

from pytest_bdd import parsers, step, then

from .eval_common_steps import *  # noqa: F403
from .eval_common_steps import UUID_RE
from .eval_labeling_steps import *  # noqa: F403

TASK_FIELDS = {"taskId", "question", "answer", "cards", "context"}
CARD_FIELDS = {"title", "price", "currency", "imageUrl"}


@step(
    parsers.re(
        r'1 synthetic trace with judge relevance "(?P<j>[^"]+)", arm "(?P<arm>[^"]+)", model "(?P<m>[^"]+)" '
        r"and tag guard_fail is snapshotted"
    )
)
def given_marked_trace(ev, j, arm, m):
    ev.seed(1, judge={"relevance": j}, arm=arm, model=m, guard_fail=True)


@step(parsers.re(r'"(?P<who>[^"]+)" submits PASS for an unknown task id'))
def when_submit_unknown(ev, who):
    ev.submit(who, str(uuid.uuid4()), "VERDICT_PASS")


@then("the NextTask response has exactly the fields task and remaining")
def then_fields(ev):
    assert set(ev.last.body) == {"task", "remaining"}, set(ev.last.body)


@then("the task has exactly the fields taskId, question, answer, cards and context")
def then_task_fields(ev):
    assert set(ev.last.body["task"]) == TASK_FIELDS, set(ev.last.body["task"])


@then("every card has exactly the fields title, price, currency and imageUrl")
def then_card_fields(ev):
    cards = ev.last.body["task"]["cards"]
    assert cards, "the served task carries no card to inspect"
    for card in cards:
        assert set(card) == CARD_FIELDS, set(card)


@then(
    parsers.re(
        r'the serialized response contains none of "(?P<a>[^"]+)", "(?P<b>[^"]+)", "(?P<c>[^"]+)" and the trace id'
    )
)
def then_no_leak(ev, a, b, c):
    needles = [a, b, c] + [s.trace_id for s in ev.seeds]
    for needle in needles:
        assert needle not in ev.last.raw, f"response leaks {needle!r}"


@then('the drained queue "q" contains a gold task, a repeated task and ordinary tasks')
def then_kinds(ev):
    served = ev.served["q"]
    qs = [s.task["question"] for s in served]
    gold = [s for s in served if s.seed and s.seed.gold_verdict]
    repeated = {q for q in qs if qs.count(q) > 1}
    ordinary = [
        s
        for s in served
        if s.seed and not s.seed.gold_verdict and qs.count(s.task["question"]) == 1
    ]
    assert gold, "no gold task was served"
    assert repeated, "no repeated task was served"
    assert ordinary, "no ordinary task was served"


@then("all drained responses have identical field sets")
def then_identical_fields(ev):
    shapes = {
        (tuple(sorted(s.task)), tuple(sorted(tuple(sorted(c)) for c in s.task["cards"])))
        for s in ev.served["q"]
    }
    assert len(shapes) == 1, shapes


@then("all drained task ids are random UUIDs without a shared prefix")
def then_uuids(ev):
    ids = [s.task["taskId"] for s in ev.served["q"]]
    assert all(re.fullmatch(UUID_RE.pattern, i) for i in ids), ids[:3]
    assert len(set(ids)) == len(ids)
    assert len({i[:8] for i in ids}) > 1, "all task ids share the same leading 8 characters"


@then("the failed response holds no task fields")
def then_no_task_fields(ev):
    assert not ev.last.ok and ev.last.body == {}, ev.last.body


@then(parsers.re(r'every task of the drained queue "(?P<key>[^"]+)" maps to a synthetic trace'))
def then_all_synthetic(ev, key):
    bad = [s.task["question"] for s in ev.served[key] if not (s.seed and s.seed.synthetic)]
    assert not bad, f"non-synthetic tasks served: {bad[:3]}"


@then(parsers.re(r'the drained queue "(?P<key>[^"]+)" holds both real and synthetic items'))
def then_both(ev, key):
    kinds = {s.seed.synthetic for s in ev.served[key] if s.seed}
    assert kinds == {True, False}, kinds


@then(parsers.re(r'the drained queue "(?P<key>[^"]+)" holds (?P<n>\d+) real items'))
def then_real_items(ev, key, n):
    real = {s.task["question"] for s in ev.served[key] if s.seed and not s.seed.synthetic}
    assert len(real) == int(n), len(real)
