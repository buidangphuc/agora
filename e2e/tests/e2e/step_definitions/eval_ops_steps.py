from __future__ import annotations

from pytest_bdd import parsers, step, then

from tests.e2e.support import erasure_events_support as eev
from tests.e2e.support import eval_grpc as g
from tests.e2e.support import eval_langfuse as elf
from tests.e2e.support import eval_stack as st

from .eval_behaviour_steps import *  # noqa: F403
from .eval_behaviour_steps import row
from .eval_common_steps import *  # noqa: F403
from .eval_controls_steps import *  # noqa: F403
from .eval_covert_steps import *  # noqa: F403
from .eval_covert_steps import replies, send, users
from .eval_judges_steps import *  # noqa: F403
from .eval_labeling_steps import *  # noqa: F403


@step(parsers.re(r'UserErased arrives for "(?P<who>[^"]+)"'))
def when_erased(ev, who):
    uid = ev.principal(who).id if who in ev.principals else users(ev)[who]["id"]
    roles = ("labeler",) if who.startswith(("labeler", "labeller")) else ("buyer",)
    eev.publish_user_erased(uid, roles=roles)


@step(
    parsers.re(
        r'a consenting buyer "(?P<name>[^"]+)" owning a thumb, a behaviour label, a review item and a Langfuse human score'
    )
)
def given_buyer_data(ev, name):
    user = st.register_buyer(True)
    ev.set_principal(name, g.buyer(user["id"]))
    users(ev)[name] = user
    hm = st.hmac_user_of(user["id"])
    t1 = ev.seed(1, scenario=None, synthetic=False, hmac_user=hm, label="ER1")[0]
    t2 = ev.seed(1, scenario=None, synthetic=False, hmac_user=hm, label="ER2")[0]
    t3 = ev.seed(1, scenario=None, synthetic=False, hmac_user=hm, guard_fail=True, label="ER3")[0]
    ev.vars["reply_lists"] = {name: [t1, t2, t3]}
    replies(ev)[name] = t1
    elf.ingest([elf.score_event(t1.trace_id, "human_relevance", "fail")])
    res = send(ev, name, t1.request_id, True)
    assert res.ok and res.body.get("stored"), f"{res.code} {res.body}"
    st.write_export([row(ev, name, 2, "card_click")])
    assert st.wait_until(
        lambda: st.count("eval_labels", "source = 'behaviour'") == 1, 150, 3
    ), "no behaviour label"
    assert st.wait_until(lambda: st.count("eval_review_items") >= 1, 60, 2), "no review item"
    res = ev.create_batch("admin-root", size=3, audience="AUDIENCE_REAL", features=["price"])
    assert res.ok, f"CreateBatch {res.code} {res.message}"
    assert st.count("eval_items") >= 1
    elf.wait_scores(
        t1.trace_id, lambda sc: any(x["name"] == "human_relevance" for x in sc), 90, "seeded score"
    )


@then(
    "within 60 seconds none of the buyer's labels, review items, text copies or snapshot rows exist"
)
def then_buyer_gone(ev):
    tables = ("eval_labels", "eval_review_items", "eval_items", "eval_trace_snapshots")
    ids = ", ".join(f"'{s.trace_id}'" for s in ev.seeds)
    where = f"trace_id IN ({ids})"
    assert st.wait_until(lambda: all(st.count(t, where) == 0 for t in tables), 60, 2), {
        t: st.count(t, where) for t in tables
    }


@then("the Langfuse human scores on the buyer's traces are deleted")
def then_buyer_scores(ev):
    ids = [s.trace_id for s in ev.seeds]
    assert st.wait_until(lambda: not any(elf.human_scores(i) for i in ids), 60, 3)
