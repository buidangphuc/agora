from __future__ import annotations

import uuid

from pytest_bdd import parsers, step, then

from tests.e2e.support import eval_grpc as g
from tests.e2e.support import eval_stack as st

from .eval_common_steps import *  # noqa: F403
from .eval_common_steps import verdict_name

LANGFUSE_RESTORE = "langfuse-restore"


def questions(ev, key):
    return [s.task["question"] for s in ev.served[key]]


def seed_of(item):
    assert (
        item.seed is not None
    ), f"served question {item.task['question']!r} matches no seeded trace"
    return item.seed


@step("Langfuse is stopped")
def given_langfuse_stopped(ev):
    ev.world.add_cleanup(st.langfuse_start)
    st.langfuse_stop()


@step("Langfuse is started again")
def when_langfuse_started(ev):
    st.langfuse_start()


@step(parsers.re(r'"(?P<who>[^"]+)" calls NextTask again'))
def when_next_task_again(ev, who):
    ev.next_task(who)


@step(parsers.re(r'"(?P<who>[^"]+)" asks for the report of an unknown batch'))
def when_report_unknown(ev, who):
    ev.call(g.ADMIN, "GetBatchReport", {"batchId": str(uuid.uuid4())}, who)


@step(parsers.re(r'"(?P<who>[^"]+)" submits (?P<v>PASS|FAIL) for the current task'))
def when_submit_current(ev, who, v):
    task = ev.current[who]
    ev.vars["last_answered"] = task["taskId"]
    ev.submit(who, task["taskId"], verdict_name(v), "wrong" if v == "FAIL" else "")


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


@step(
    parsers.re(
        r'"(?P<who>[^"]+)" submits FAIL again for the same task with critique "(?P<c>[^"]*)" and edited answer "(?P<e>[^"]*)"'
    )
)
def when_submit_again(ev, who, c, e):
    ev.submit(who, ev.vars["last_answered"], "VERDICT_FAIL", c, e)


@step(parsers.re(r'"(?P<who>[^"]+)" submits (?P<v>PASS|FAIL) for the task of "(?P<owner>[^"]+)"'))
def when_submit_foreign(ev, who, v, owner):
    ev.submit(who, ev.current[owner]["taskId"], verdict_name(v), "wrong" if v == "FAIL" else "")


@step(
    parsers.re(r'"(?P<who>[^"]+)" submits the invalid case "(?P<case>[^"]+)" for the current task')
)
def when_submit_invalid(ev, who, case):
    tid = ev.current[who]["taskId"]
    ev.vars["unanswered"] = tid
    verdict, critique, edited = {
        "unspecified": ("VERDICT_UNSPECIFIED", "", ""),
        "fail_no_critique": ("VERDICT_FAIL", "", ""),
        "critique_2001": ("VERDICT_FAIL", "ầ" * 2001, ""),
        "edited_8001": ("VERDICT_PASS", "", "ầ" * 8001),
    }[case]
    ev.submit(who, tid, verdict, critique, edited)


@step(
    parsers.re(
        r'"(?P<who>[^"]+)" submits FAIL with a critique of 2000 and an edited answer of 8000 three-byte characters'
    )
)
def when_submit_boundary(ev, who):
    ev.submit(who, ev.current[who]["taskId"], "VERDICT_FAIL", "ầ" * 2000, "ầ" * 8000)


@then(parsers.re(r'the drained queue "(?P<key>[^"]+)" holds (?P<n>\d+) distinct items'))
def then_distinct(ev, key, n):
    qs = questions(ev, key)
    assert (
        len(qs) == len(set(qs)) == int(n)
    ), f"{len(qs)} tasks, {len(set(qs))} distinct, wanted {n}"


@then(parsers.re(r'the drained queues "(?P<a>[^"]+)" and "(?P<b>[^"]+)" hold different item sets'))
def then_differ(ev, a, b):
    assert set(questions(ev, a)) != set(
        questions(ev, b)
    ), "both batches drew the identical item set"


@then(
    parsers.re(
        r'the drained queues "(?P<a>[^"]+)" and "(?P<b>[^"]+)" hold the same items in a different order'
    )
)
def then_order(ev, a, b):
    qa, qb = questions(ev, a), questions(ev, b)
    assert set(qa) == set(qb), "the two labellers were served different items"
    assert qa != qb, "both labellers were served the identical order"


@then(parsers.re(r'the batch report of "(?P<key>[^"]+)" shows size (?P<n>\d+)'))
def then_report_size(ev, key, n):
    assert ev.report(key)["size"] == int(n)


@then(
    parsers.re(
        r'the batch report of "(?P<key>[^"]+)" shows ordinary_done (?P<o>\d+) and controls_done (?P<c>\d+)'
    )
)
def then_report_done(ev, key, o, c):
    rep = ev.report(key)
    assert (rep.get("ordinaryDone", 0), rep.get("controlsDone", 0)) == (int(o), int(c)), rep


@then(
    parsers.re(
        r'the drained queue "(?P<key>[^"]+)" holds (?P<n>\d+) items of stratum "(?P<f>[^/"]+)/(?P<s>[^"]+)"'
    )
)
def then_stratum(ev, key, n, f, s):
    got = [
        1 for item in ev.served[key] if (seed_of(item).feature, seed_of(item).scenario) == (f, s)
    ]
    assert len(got) == int(n), f"stratum {f}/{s} holds {len(got)} items, wanted {n}"


@then(
    parsers.re(
        r'the stored batch "(?P<key>[^"]+)" holds size (?P<size>\d+) and ratios (?P<g>\S+) (?P<r>\S+) (?P<d>\S+)'
    )
)
def then_stored_batch(ev, key, size, g, r, d):
    batch_id = ev.batches[key]
    got = st.rows(
        "SELECT size, gold_ratio, repeat_ratio, double_ratio FROM eval_batches "
        f"WHERE batch_id::text = {st.sql_lit(batch_id)}"
    )
    assert got, f"no eval_batches row for {batch_id}"
    sz, gr, rr, dr = got[0]
    assert (int(sz), float(gr), float(rr), float(dr)) == (
        int(size),
        float(g),
        float(r),
        float(d),
    ), got


@then("no item text is stored")
def then_no_items(ev):
    assert st.count("eval_items") == 0


@then("both NextTask responses carry the same task id")
def then_same_task(ev):
    a, b = ev.results[-2], ev.results[-1]
    assert a.ok and b.ok and a.body["task"]["taskId"] == b.body["task"]["taskId"], (a.body, b.body)


@then(parsers.re(r"the response reports remaining (?P<n>\d+)"))
def then_remaining(ev, n):
    assert ev.last.ok and ev.last.body.get("task"), f"{ev.last.code} {ev.last.body}"
    assert int(ev.last.body["remaining"]) == int(n), ev.last.body


@then(
    parsers.re(
        r'the drained queue "(?P<key>[^"]+)" served (?P<a>\d+) items of feature "(?P<fa>[^"]+)" followed by (?P<b>\d+) '
        r'items of feature "(?P<fb>[^"]+)"'
    )
)
def then_two_batches(ev, key, a, fa, b, fb):
    feats = [seed_of(item).feature for item in ev.served[key]]
    assert feats == [fa] * int(a) + [fb] * int(b), feats


@then(
    parsers.re(
        r'the drained queue "(?P<key>[^"]+)" reported remaining (?P<a>\d+) down to 1 and then (?P<b>\d+) down to 1'
    )
)
def then_remaining_series(ev, key, a, b):
    got = [item.remaining for item in ev.served[key]]
    assert got == list(range(int(a), 0, -1)) + list(range(int(b), 0, -1)), got


@then("the submit response is empty")
def then_submit_empty(ev):
    assert ev.last.body == {}, ev.last.body


@then("the new task differs from the answered one")
def then_new_task(ev):
    assert ev.last.ok and ev.last.body.get("task"), ev.last.body
    assert ev.last.body["task"]["taskId"] != ev.vars["last_answered"]


@then("the unanswered task is served again")
def then_unanswered_again(ev):
    assert ev.last.ok and ev.last.body.get("task"), ev.last.body
    assert ev.last.body["task"]["taskId"] == ev.vars["unanswered"]


@then(
    parsers.re(
        r"the stored FAIL label has a critique of (?P<c>\d+) and an edited answer of (?P<e>\d+) code points"
    )
)
def then_stored_lengths(ev, c, e):
    got = st.rows(
        "SELECT char_length(critique), char_length(edited_answer) FROM eval_labels "
        "WHERE verdict::text ILIKE '%fail%'"
    )
    assert got == [[c, e]], got


@then(parsers.re(r'exactly one label is stored and its critique is "(?P<c>[^"]*)"'))
def then_one_label(ev, c):
    got = st.rows("SELECT critique FROM eval_labels")
    assert got == [[c]], got
