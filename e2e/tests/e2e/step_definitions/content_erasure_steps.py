"""Steps for the engagement, chat and notification `user_erasure.feature` files (change content-user-erasure).

A `UserErased` envelope is produced to the real `identity.events` topic; every observation is through
public gateway RPCs or the broker (DLQ topics, consumer-group lag). The only direct database reads are
engagement_db fields that no RPC exposes (hide_reason, hidden_by, hidden_at, reports.reporter_id,
review_helpful_votes, follows.seller_id); seeding a moderator id into hidden_by is the one write, because
the shared seed admin must not be erased.
"""

from __future__ import annotations

import uuid
from collections.abc import Callable
from typing import Any

from pytest_bdd import given, parsers, then, when

from tests.e2e.support import erasure_events_support as ev
from tests.e2e.support import oic_order_support as s
from tests.e2e.support import order_lifecycle_support as ol
from tests.e2e.support import order_work_support as nw
from tests.e2e.support import review_order_support as ros

ENG = "/platform.engagement.v1.EngagementService"
CHAT = "/platform.chat.v1.ChatService"
NOTIF = "/platform.notification.v1.NotificationService"
MASK_NAME = "Người dùng đã xóa"
MASK_TEXT = "Tin nhắn đã bị xóa"
SETTLE_S = 8.0
GROUPS = {
    "engagement": ev.ENGAGEMENT_GROUP,
    "chat": ev.CHAT_GROUP,
    "notification": ev.NOTIFICATION_GROUP,
}
DLQS = {
    "engagement": ev.ENGAGEMENT_DLQ,
    "chat": ev.CHAT_DLQ,
    "notification": ev.NOTIFICATION_DLQ,
}


def _d(oic) -> dict:
    return oic.data.setdefault("cerase", {})


def _sub(oic, key: str) -> dict:
    return _d(oic).setdefault(key, {})


def _a(oic, name: str) -> s.Actor:
    return oic.actors[name]


def _uid(oic, name: str) -> str:
    return _a(oic, name).user_id


def _lid(oic, listing: str) -> str:
    return oic.listings[listing]["id"]


def _call(oic, actor, service: str, method: str, body: dict | None = None) -> dict:
    return s.ok(s.post(oic, actor, service, method, body or {}))


def _buyer(oic, name: str) -> s.Actor:
    return oic.actors.get(name) or s.register(oic, name, "buyer")


def _psql(sql: str) -> str:
    return ros.engagement_psql(sql)


def _lit(v: str) -> str:
    return ros.sql_lit(v)


def _intact(oic, name: str, probe: Callable[[], bool]) -> None:
    _sub(oic, "intact")[name] = probe


# ── shared actors ────────────────────────────────────────────────────────
@given(parsers.parse('a seller "{name}" with a listing "{listing}"'))
def given_seller_listing(oic, name: str, listing: str) -> None:
    seller = oic.actors.get(name) or s.register(oic, name, "seller")
    s.create_listing(oic, listing, seller, 200, price=100_000)


@given(parsers.parse('a seller "{name}" with listings "{l1}" and "{l2}"'))
def given_seller_two(oic, name: str, l1: str, l2: str) -> None:
    seller = oic.actors.get(name) or s.register(oic, name, "seller")
    s.create_listing(oic, l1, seller, 200, price=100_000)
    s.create_listing(oic, l2, seller, 200, price=100_000)


@given(parsers.re(r'a buyer "(?P<name>[^"]+)"'))
def given_buyer(oic, name: str) -> None:
    _buyer(oic, name)


# ── UserErased events ────────────────────────────────────────────────────
@when(parsers.parse('a UserErased event for "{name}" is consumed'))
def when_event(oic, name: str) -> None:
    _sub(oic, "events")[name] = ev.publish_user_erased(_uid(oic, name))


@when(parsers.parse('a UserErased event for the seller "{name}" is consumed'))
def when_event_seller(oic, name: str) -> None:
    _sub(oic, "events")[name] = ev.publish_user_erased(_uid(oic, name), roles=("seller",))


# ── state snapshots used by the replay scenario ──────────────────────────
def _state(oic, service: str, name: str) -> Any:
    return _sub(oic, "state_fn")[name]()


def _remember_settled(oic, name: str, fn: Callable[[], Any]) -> None:
    _sub(oic, "state_fn")[name] = fn
    _sub(oic, "settled")[name] = fn()


# ═════════════════════════ engagement ════════════════════════════════════
def _reviews(oic, listing: str) -> list[dict]:
    return ros.list_reviews(_lid(oic, listing)).get("reviews", [])


def _review_row(oic, name: str, listing: str) -> dict:
    rid = _sub(oic, "review")[name]
    for r in _reviews(oic, listing):
        if r.get("id") == rid:
            return r
    return {}


@given(
    parsers.parse(
        'a buyer "{name}" with a verified {rating:d}-star review "{comment}" on "{listing}"'
    )
)
def given_review(oic, name: str, rating: int, comment: str, listing: str) -> None:
    buyer = _buyer(oic, name)
    seller = oic.listings[listing]["seller"]
    r = ros.seed_verified_review(oic, buyer, seller, _lid(oic, listing), rating, comment)
    _sub(oic, "review")[name] = r["id"]
    _sub(oic, "review_listing")[name] = listing
    uid = buyer.user_id

    def intact() -> bool:
        row = _review_row(oic, name, listing)
        return bool(row) and row.get("userId") == uid and row.get("userName") != MASK_NAME

    _intact(oic, name, intact)
    _remember_settled(oic, name, lambda: (_review_row(oic, name, listing), _favs(oic, name)))


def _favs(oic, name: str) -> list[str]:
    return _call(oic, _a(oic, name), ENG, "ListFavorites", {"page": {"pageSize": 100}}).get(
        "listingIds", []
    )


@then(
    parsers.parse(
        'the review of "{name}" on "{listing}" reads rating {rating:d}, comment "{comment}" and author name "Người dùng đã xóa" without the id of "{who}"'
    )
)
def then_review_anonymised(
    oic, name: str, listing: str, rating: int, comment: str, who: str
) -> None:
    uid = _uid(oic, who)
    row = ev.wait_for(
        lambda: _review_row(oic, name, listing),
        lambda r: bool(r) and r.get("userName") == MASK_NAME,
        f"review of {name} was not anonymised",
    )
    assert row.get("rating") == rating, row
    assert row.get("comment") == comment, row
    assert row.get("userId") != uid, f"review still carries the erased id: {row}"


# Q&A
def _questions(oic, listing: str) -> list[dict]:
    return _call(
        oic,
        None,
        ENG,
        "ListQuestionsByListing",
        {"listingId": _lid(oic, listing), "page": {"pageSize": 100}},
    ).get("questions", [])


# rating summary
# moderation
@given(parsers.parse('the admin hides the review of "{name}" with the reason "{reason}"'))
def given_hide(oic, name: str, reason: str) -> None:
    admin = oic.actors.get("admin") or s.login_admin(oic)
    _call(oic, admin, ENG, "HideReview", {"reviewId": _sub(oic, "review")[name], "reason": reason})


# isolation
@given(parsers.parse('"{name}" asked "{text}" on "{listing}" and favourited "{l2}"'))
def given_b_content(oic, name: str, text: str, listing: str, l2: str) -> None:
    buyer = _a(oic, name)
    q = _call(
        oic, buyer, ENG, "AskQuestion", {"listingId": _lid(oic, listing), "questionText": text}
    )
    _sub(oic, "question")[f"{name}:{text}"] = q["question"]["id"]
    _call(oic, buyer, ENG, "AddFavorite", {"listingId": _lid(oic, l2)})
    _d(oic)["b_listing"] = listing


def _content(oic, name: str) -> dict:
    listing = _d(oic)["b_listing"]
    mine = [q for q in _questions(oic, listing) if q.get("userId") == _uid(oic, name)]
    return {
        "review": _review_row(oic, name, _sub(oic, "review_listing")[name]),
        "questions": mine,
        "favourites": _favs(oic, name),
    }


@given(parsers.parse('the content of "{name}" is recorded'))
def given_content_recorded(oic, name: str) -> None:
    _sub(oic, "content")[name] = _content(oic, name)
    assert _sub(oic, "content")[name]["review"] and _sub(oic, "content")[name]["questions"]


@then(parsers.parse('the content of "{name}" is unchanged'))
def then_content_unchanged(oic, name: str) -> None:
    assert _content(oic, name) == _sub(oic, "content")[name], f"content of {name} changed"


# wrong-topic
# deletes
@given(parsers.parse('buyers "{a}", "{b}" and "{c}" who follow "{s1}" and "{s2}"'))
def given_followers(oic, a: str, b: str, c: str, s1: str, s2: str) -> None:
    for n in (a, b, c):
        buyer = _buyer(oic, n)
        for sel in (s1, s2):
            _call(oic, buyer, ENG, "FollowSeller", {"sellerId": _uid(oic, sel)})
    _d(oic)["followers"] = (a, b, c)
    _d(oic)["follow_other"] = s2


def _followed(oic, n: str) -> list[str]:
    return _call(oic, _a(oic, n), ENG, "ListFollowedSellers", {"page": {"pageSize": 100}}).get(
        "sellerIds", []
    )


@then(
    parsers.parse(
        'zero follows with seller "{seller}" remain and each of "{a}", "{b}" and "{c}" still follows only "{other}"'
    )
)
def then_followers_gone(oic, seller: str, a: str, b: str, c: str, other: str) -> None:
    sid = _uid(oic, seller)
    ev.wait_for(
        lambda: int(_psql(f"SELECT count(*) FROM follows WHERE seller_id = {_lit(sid)}") or 0),
        lambda n: n == 0,
        f"followers of {seller} not deleted",
    )
    for n in (a, b, c):
        assert _followed(oic, n) == [_uid(oic, other)], f"follows of {n}: {_followed(oic, n)}"


# reports about content
# one hour
# ═════════════════════════ chat ══════════════════════════════════════════
def _thread(oic, buyer: s.Actor, seller: s.Actor, listing: str) -> str:
    t = _call(
        oic,
        buyer,
        CHAT,
        "GetOrCreateThread",
        {"sellerId": seller.user_id, "listingId": _lid(oic, listing)},
    )
    return t["thread"]["id"]


def _send(oic, actor: s.Actor, tid: str, text: str, **extra) -> dict:
    return _call(oic, actor, CHAT, "SendMessage", {"threadId": tid, "content": text, **extra})[
        "message"
    ]


def _messages(oic, actor: s.Actor, tid: str) -> list[dict]:
    return _call(
        oic, actor, CHAT, "GetThreadMessages", {"threadId": tid, "page": {"pageSize": 100}}
    ).get("messages", [])


def _threads(oic, actor: s.Actor) -> list[dict]:
    return _call(oic, actor, CHAT, "ListThreads", {"page": {"pageSize": 100}}).get("threads", [])


def _chat_probe(oic, name: str, seller: str, tid: str, texts: list[str]) -> None:
    def intact() -> bool:
        got = [
            m.get("content")
            for m in _messages(oic, _a(oic, seller), tid)
            if m.get("senderId") == _uid(oic, name)
        ]
        return got == texts

    _intact(oic, name, intact)
    _remember_settled(oic, name, lambda: _messages(oic, _a(oic, seller), tid))


@given(
    parsers.parse(
        'a buyer "{name}" who sent 3 messages in a thread with "{seller}" on "{listing}" where "{s2}" sent 2'
    )
)
def given_thread(oic, name: str, seller: str, listing: str, s2: str) -> None:
    buyer = _buyer(oic, name)
    sel = _a(oic, seller)
    tid = _thread(oic, buyer, sel, listing)
    mine: list[str] = []
    theirs: list[str] = []
    for i in range(1, 4):
        t = f"{name}-tin-{i}-{uuid.uuid4().hex[:4]}"
        _send(oic, buyer, tid, t)
        mine.append(t)
        if i <= 2:
            t2 = f"{seller}-tra-loi-{i}-{uuid.uuid4().hex[:4]}"
            _send(oic, sel, tid, t2)
            theirs.append(t2)
    ch = _sub(oic, "chat")
    ch[name] = {"tid": tid, "mine": mine, "theirs": theirs, "seller": seller, "listing": listing}
    _chat_probe(oic, name, seller, tid, mine)


@then(
    parsers.parse(
        'the 3 messages of "{name}" read "Tin nhắn đã bị xóa" with sender name "Người dùng đã xóa", the 2 messages of "{seller}" are unchanged and the thread still lists for "{s2}"'
    )
)
def then_messages_replaced(oic, name: str, seller: str, s2: str) -> None:
    info = _sub(oic, "chat")[name]
    uid = _uid(oic, name)
    sel = _a(oic, seller)

    def mine() -> list[dict]:
        return [m for m in _messages(oic, sel, info["tid"]) if m.get("senderId") == uid]

    got = ev.wait_for(
        mine,
        lambda ms: len(ms) == 3 and all(m.get("content") == MASK_TEXT for m in ms),
        "messages of the erased user were not replaced",
    )
    assert all(m.get("senderName") == MASK_NAME for m in got), got
    theirs = [
        m.get("content")
        for m in _messages(oic, sel, info["tid"])
        if m.get("senderId") == sel.user_id
    ]
    assert theirs == info["theirs"], f"counterparty messages changed: {theirs}"
    assert any(
        t.get("id") == info["tid"] for t in _threads(oic, sel)
    ), "thread no longer lists for the seller"


@given(parsers.parse('the thread of "{name}" is recorded'))
def given_thread_recorded(oic, name: str) -> None:
    info = _sub(oic, "chat")[name]
    sel = _a(oic, info["seller"])
    info["before_msgs"] = _messages(oic, sel, info["tid"])
    info["before_thread"] = next(t for t in _threads(oic, sel) if t["id"] == info["tid"])


@then(parsers.parse('the messages and thread of "{name}" are unchanged'))
def then_thread_unchanged(oic, name: str) -> None:
    info = _sub(oic, "chat")[name]
    sel = _a(oic, info["seller"])
    assert (
        _messages(oic, sel, info["tid"]) == info["before_msgs"]
    ), "messages of the other user changed"
    now = next(t for t in _threads(oic, sel) if t["id"] == info["tid"])
    assert now == info["before_thread"], "thread of the other user changed"


# ═════════════════════════ notification ═════════════════════════════════
def _feed(oic, name: str) -> list[dict]:
    return nw.feed(oic, _a(oic, name))


def _subs(oic, name: str) -> list[dict]:
    return _call(oic, _a(oic, name), NOTIF, "ListAlertSubscriptions", {}).get("subscriptions", [])


def _prefs(oic, name: str) -> dict:
    return _call(oic, _a(oic, name), NOTIF, "GetNotificationPrefs", {}).get("prefs", {}) or {}


def _is_default_prefs(p: dict) -> bool:
    return (
        p.get("digestFreq", "DIGEST_FREQUENCY_OFF") == "DIGEST_FREQUENCY_OFF"
        and p.get("typeEnabled", {}).get("NOTIFICATION_TYPE_ORDER") is not False
    )


def _notif_snapshot(oic, name: str) -> dict:
    return {
        "feed": sorted(n.get("id") for n in _feed(oic, name)),
        "subs": sorted(x.get("id") for x in _subs(oic, name)),
        "prefs": _prefs(oic, name),
    }


@given(
    parsers.parse(
        'a buyer "{name}" with notifications, 2 alert subscriptions on "{listing}" and a preferences row'
    )
)
def given_notif_user(oic, name: str, listing: str) -> None:
    buyer = _buyer(oic, name)
    ol.place(oic, buyer, listing, 1, "PAYMENT_METHOD_MOCK_MOMO")
    ev.wait_for(
        lambda: _feed(oic, name), bool, f"{name} got no notification from the order", timeout=45.0
    )
    for kind in ("ALERT_TYPE_PRICE_DROP", "ALERT_TYPE_BACK_IN_STOCK"):
        _call(oic, buyer, NOTIF, "SubscribeAlert", {"listingId": _lid(oic, listing), "type": kind})
    _call(
        oic,
        buyer,
        NOTIF,
        "UpdateNotificationPrefs",
        {
            "prefs": {
                "typeEnabled": {"NOTIFICATION_TYPE_ORDER": False},
                "digestFreq": "DIGEST_FREQUENCY_DAILY",
            }
        },
    )
    assert len(_subs(oic, name)) == 2
    assert not _is_default_prefs(_prefs(oic, name)), _prefs(oic, name)
    _sub(oic, "notif")[name] = _notif_snapshot(oic, name)

    def intact() -> bool:
        return (
            len(_feed(oic, name)) >= 1
            and len(_subs(oic, name)) == 2
            and not _is_default_prefs(_prefs(oic, name))
        )

    _intact(oic, name, intact)
    _sub(oic, "state_fn")[name] = lambda: _notif_snapshot(oic, name)
    _sub(oic, "settled")[name] = None


@then(
    parsers.parse('"{name}" has no notifications, no alert subscriptions and default preferences')
)
def then_notif_gone(oic, name: str) -> None:
    ev.wait_for(
        lambda: (
            len(_feed(oic, name)),
            len(_subs(oic, name)),
            _is_default_prefs(_prefs(oic, name)),
        ),
        lambda c: c == (0, 0, True),
        f"notification data of {name} not deleted",
    )
    _sub(oic, "settled")[name] = _notif_snapshot(oic, name)


@given(parsers.parse('the notification data of "{name}" is recorded'))
def given_notif_recorded(oic, name: str) -> None:
    _sub(oic, "notif")[name] = _notif_snapshot(oic, name)


@then(parsers.parse('the notification data of "{name}" is unchanged'))
def then_notif_unchanged(oic, name: str) -> None:
    assert (
        _notif_snapshot(oic, name) == _sub(oic, "notif")[name]
    ), f"notification data of {name} changed"
