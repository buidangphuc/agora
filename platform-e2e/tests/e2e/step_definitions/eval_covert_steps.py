from __future__ import annotations

import uuid

from pytest_bdd import parsers, step, then

from tests.e2e.support import eval_grpc as g
from tests.e2e.support import eval_stack as st

from .eval_common_steps import *  # noqa: F403
from .eval_common_steps import verdict_name
from .eval_labeling_steps import *  # noqa: F403

ITEM_FIELDS = {"itemId", "question", "answer", "cards", "createdAt"}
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


@step(
    parsers.re(
        r'1 guard-failed real trace of feature "(?P<f>[^"]+)" and arm "(?P<arm>[^"]+)" is snapshotted'
    )
)
def given_guard_failed_marked(ev, f, arm):
    review_seeds(ev).extend(
        ev.seed(
            1,
            feature=f,
            arm=arm,
            scenario=None,
            synthetic=False,
            guard_fail=True,
            hmac_user=real_user(),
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


@step(
    parsers.re(
        r'"(?P<who>[^"]+)" resolves the review item of trace (?P<n>\d+) with (?P<v>PASS|FAIL) and reason "(?P<r>[^"]*)"'
    )
)
def when_resolve(ev, who, n, v, r):
    seed = review_seeds(ev)[int(n) - 1]
    known = ev.vars.setdefault("review_items", {})
    item = known.get(seed.trace_id) or item_for(ev, seed, who)
    known[seed.trace_id] = item
    ev.call(
        g.ADMIN,
        "ResolveReviewItem",
        {"itemId": item["itemId"], "verdict": verdict_name(v), "reason": r},
        who,
    )


@step(
    parsers.re(
        r'"(?P<who>[^"]+)" resolves the review item of trace (?P<n>\d+) with the invalid case "(?P<case>[^"]+)"'
    )
)
def when_resolve_invalid(ev, who, n, case):
    item = item_for(ev, review_seeds(ev)[int(n) - 1], who)
    verdict, reason = {
        "empty_reason": ("VERDICT_FAIL", ""),
        "reason_2001": ("VERDICT_FAIL", "ầ" * 2001),
        "unspecified": ("VERDICT_UNSPECIFIED", "reason"),
    }[case]
    ev.call(
        g.ADMIN,
        "ResolveReviewItem",
        {"itemId": item["itemId"], "verdict": verdict, "reason": reason},
        who,
    )


@step(
    parsers.re(
        r'"(?P<who>[^"]+)" resolves the review item of trace (?P<n>\d+) with FAIL and a reason of 2000 characters'
    )
)
def when_resolve_2000(ev, who, n):
    item = item_for(ev, review_seeds(ev)[int(n) - 1], who)
    body = {"itemId": item["itemId"], "verdict": "VERDICT_FAIL", "reason": "ầ" * 2000}
    ev.call(g.ADMIN, "ResolveReviewItem", body, who)


@step(parsers.re(r'"(?P<who>[^"]+)" resolves an unknown review item with (?P<v>PASS|FAIL)'))
def when_resolve_unknown(ev, who, v):
    body = {"itemId": str(uuid.uuid4()), "verdict": verdict_name(v), "reason": "r"}
    ev.call(g.ADMIN, "ResolveReviewItem", body, who)


@step(parsers.re(r'"(?P<who>[^"]+)" lists review items with page size (?P<n>\d+)'))
def when_list_review(ev, who, n):
    res = ev.call(g.ADMIN, "ListReviewItems", {"pageSize": int(n)}, who)
    ev.vars["pages"] = [res]


@step(parsers.re(r'"(?P<who>[^"]+)" lists the next review page with page size (?P<n>\d+)'))
def when_list_next(ev, who, n):
    token = ev.vars["pages"][-1].body.get("nextPageToken", "")
    res = ev.call(g.ADMIN, "ListReviewItems", {"pageSize": int(n), "pageToken": token}, who)
    ev.vars["pages"].append(res)


@then(
    parsers.re(
        r'within (?P<s>\d+) seconds "(?P<who>[^"]+)" can list (?P<n>\d+) pending review items'
    )
)
def then_can_list(ev, s, who, n):
    ok = st.wait_until(lambda: len(list_all(ev, who)) == int(n), float(s), 3)
    assert ok, f"{len(list_all(ev, who))} pending review items, wanted {n}"


@then(
    parsers.re(
        r"the review page holds (?P<n>\d+) items and (?P<tok>a next page token|no next page token)"
    )
)
def then_review_page(ev, n, tok):
    res = ev.last
    assert res.ok, f"{res.code} {res.message}"
    assert len(res.body.get("items", [])) == int(n), len(res.body.get("items", []))
    assert bool(res.body.get("nextPageToken")) == (tok == "a next page token")


@then("no review item repeats across the two pages")
def then_no_repeat(ev):
    ids = [i["itemId"] for page in ev.vars["pages"] for i in page.body.get("items", [])]
    assert len(ids) == len(set(ids)) == 150, (len(ids), len(set(ids)))


@then(
    "each listed review item has exactly the fields itemId, question, answer, cards and createdAt"
)
def then_item_fields(ev):
    items = ev.last.body["items"]
    assert items
    for item in items:
        assert set(item) == ITEM_FIELDS, set(item)


@then("every listed review card has exactly the fields title, price, currency and imageUrl")
def then_item_cards(ev):
    cards = [c for item in ev.last.body["items"] for c in item["cards"]]
    assert cards, "no card to inspect"
    for card in cards:
        assert set(card) == CARD_FIELDS, set(card)


@then(
    parsers.re(
        r'the serialized listing contains none of "(?P<a>[^"]+)", "(?P<b>[^"]+)", "(?P<c>[^"]+)" and the trace id'
    )
)
def then_listing_no_leak(ev, a, b, c):
    for needle in [a, b, c] + [s.trace_id for s in ev.seeds]:
        assert needle not in ev.last.raw, f"listing leaks {needle!r}"


@then(
    parsers.re(
        r"the stored labels are PASS for trace 1 and FAIL for trace 2 with source moderator_review"
    )
)
def then_review_labels(ev):
    got = sorted(st.rows("SELECT upper(verdict::text), source FROM eval_labels"))
    assert len(got) == 2 and {r[1] for r in got} == {"moderator_review"}, got
    assert sorted("FAIL" in r[0] for r in got) == [False, True], got


@then("neither review item is pending any more")
def then_not_pending(ev):
    pending = {i["question"] for i in list_all(ev)}
    assert not pending & {s.question for s in review_seeds(ev)}, pending


@then("the review item of trace 1 is still pending")
def then_still_pending(ev):
    pending = {i["question"] for i in list_all(ev)}
    assert review_seeds(ev)[0].question in pending


@then("exactly one review label is stored and it is PASS")
def then_one_review_label(ev):
    got = st.rows("SELECT upper(verdict::text), source FROM eval_labels")
    assert len(got) == 1 and got[0][1] == "moderator_review" and "PASS" in got[0][0], got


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


@step(parsers.re(r'a buyer "(?P<name>[^"]+)" with analytics consent and an unsnapshotted reply'))
def given_buyer_unsnapshotted(ev, name):
    seed = make_buyer(ev, name, True, wait=False)
    assert not ev.is_snapshotted(
        seed
    ), "the reply was snapshotted before the scenario could call (poll interval too short)"


@step(parsers.re(r'the reply of "(?P<name>[^"]+)" has been snapshotted'))
def when_snapshotted(ev, name):
    ev.wait_snapshotted([replies(ev)[name]])


@step("the identity service is stopped")
def given_identity_stopped(ev):
    ev.world.add_cleanup(st.identity_start)
    st.identity_stop()


def send(ev, who, request_id, helpful):
    return ev.call(
        g.FEEDBACK, "RecordAssistantFeedback", {"requestId": request_id, "helpful": helpful}, who
    )


@step(parsers.re(r'"(?P<who>[^"]+)" sends helpful=(?P<h>true|false) for reply 1'))
def when_send_own(ev, who, h):
    send(ev, who, replies(ev)[who].request_id, h == "true")


@step(
    parsers.re(
        r'"(?P<who>[^"]+)" sends helpful=(?P<h>true|false) for reply 1 of "(?P<owner>[^"]+)"'
    )
)
def when_send_other(ev, who, h, owner):
    send(ev, who, replies(ev)[owner].request_id, h == "true")


@step(parsers.re(r'"(?P<who>[^"]+)" sends helpful=(?P<h>true|false) for an unknown request id'))
def when_send_unknown(ev, who, h):
    send(ev, who, f"req-unknown-{uuid.uuid4().hex[:12]}", h == "true")


@step(parsers.re(r'"(?P<who>[^"]+)" sends helpful=(?P<h>true|false) for an empty request id'))
def when_send_empty(ev, who, h):
    send(ev, who, "", h == "true")


@step(
    parsers.re(
        r'"(?P<who>[^"]+)" sends helpful=(?P<h>true|false) for a request id of 129 characters'
    )
)
def when_send_129(ev, who, h):
    send(ev, who, "r" * 129, h == "true")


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


@then(
    parsers.re(
        r"within (?P<s>\d+) seconds exactly one (?P<v>FAIL|PASS) label with source buyer_thumb exists for reply 1"
    )
)
def then_thumb_label_within(ev, s, v):
    def rows():
        return st.rows(
            "SELECT upper(verdict::text), source FROM eval_labels WHERE source = 'buyer_thumb'"
        )

    assert st.wait_until(lambda: len(rows()) == 1 and v in rows()[0][0], float(s), 3), rows()


@then("no label exists for reply 1")
def then_no_thumb(ev):
    assert st.count("eval_labels") == 0


@then("both NOT_FOUND messages are identical")
def then_same_messages(ev):
    a, b = ev.results[-2], ev.results[-1]
    assert a.code == b.code == "NOT_FOUND" and a.message == b.message, (a.message, b.message)
