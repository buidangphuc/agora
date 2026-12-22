from __future__ import annotations

import uuid

from pytest_bdd import parsers, step, then

from tests.e2e.support import eval_grpc as g
from tests.e2e.support import eval_stack as st

from .eval_common_steps import *  # noqa: F403
from .eval_labeling_steps import *  # noqa: F403

CARD_FIELDS = {"title", "price", "currency", "imageUrl"}
LIST_WAIT_S = 30


def review_seeds(ev):
    return ev.vars.setdefault("review_seeds", [])


def real_user():
    return st.hmac_user_of(f"real-{uuid.uuid4().hex[:10]}")


def list_all(ev, who="admin-root"):
    items, token = [], ""
    for _ in range(50):
        res = g.call(g.ADMIN, "ListReviewItems", {"pageSize": 100, "pageToken": token}, ev.who(who))
        assert res.ok, f"ListReviewItems {res.code} {res.message}"
        items += res.body.get("items", [])
        token = res.body.get("nextPageToken", "")
        if not token:
            return items
    raise AssertionError("ListReviewItems did not end")


def item_for(ev, seed, who="admin-root", budget=LIST_WAIT_S):
    def find():
        for item in list_all(ev, who):
            if item["question"] == seed.question:
                return item
        return None

    got = st.wait_until(find, budget, 1.5)
    assert got, f"no review item for the trace within {budget}s"
    return got


@step(parsers.re(r"(?P<n>\d+) guard-failed real traces? (?:is|are) snapshotted"))
def given_guard_failed(ev, n):
    review_seeds(ev).extend(
        ev.seed(
            int(n),
            scenario=None,
            synthetic=False,
            guard_fail=True,
            hmac_user=real_user(),
            label="GF",
        )
    )


@then(
    parsers.re(
        r'within (?P<s>\d+) seconds "(?P<who>[^"]+)" lists a pending review item for that trace'
    )
)
def then_item_listed(ev, s, who):
    seed = review_seeds(ev)[0]
    item_for(ev, seed, who, float(s))
    res = g.call(g.ADMIN, "ListReviewItems", {"pageSize": 100}, ev.who(who))
    ev.last = res
    assert any(i["question"] == seed.question for i in res.body.get("items", []))


def replies(ev):
    return ev.vars.setdefault("replies", {})


def users(ev):
    return ev.vars.setdefault("users", {})


def make_buyer(ev, name, consent, *, wait=True, request_id=None):
    user = st.register_buyer(consent)
    ev.set_principal(name, g.buyer(user["id"]))
    users(ev)[name] = user
    seed = ev.seed(
        1,
        scenario=None,
        synthetic=False,
        hmac_user=st.hmac_user_of(user["id"]),
        wait=wait,
        request_id=request_id,
        label="BF",
    )[0]
    replies(ev)[name] = seed
    return seed


@step(
    parsers.re(
        r'a buyer "(?P<name>[^"]+)" (?P<c>with|without) analytics consent and 1 snapshotted reply'
        r"(?P<long> with a 128 character request id)?"
    )
)
def given_buyer(ev, name, c, long):
    make_buyer(ev, name, c == "with", request_id=("r" * 128) if long else None)


def send(ev, who, request_id, helpful):
    return ev.call(
        g.FEEDBACK, "RecordAssistantFeedback", {"requestId": request_id, "helpful": helpful}, who
    )


@step(parsers.re(r'"(?P<who>[^"]+)" sends helpful=(?P<h>true|false) for reply 1'))
def when_send_own(ev, who, h):
    send(ev, who, replies(ev)[who].request_id, h == "true")


@then(parsers.re(r"the response says stored (?P<v>true|false)"))
def then_stored(ev, v):
    assert ev.last.ok, f"{ev.last.code} {ev.last.message}"
    assert bool(ev.last.body.get("stored", False)) == (v == "true"), ev.last.body


@then(parsers.re(r"exactly one (?P<v>FAIL|PASS) label with source buyer_thumb exists for reply 1"))
def then_thumb_label(ev, v):
    got = st.rows(
        "SELECT upper(verdict::text), source FROM eval_labels WHERE source = 'buyer_thumb'"
    )
    assert len(got) == 1 and v in got[0][0], got


@then("no label exists for reply 1")
def then_no_thumb(ev):
    assert st.count("eval_labels") == 0
