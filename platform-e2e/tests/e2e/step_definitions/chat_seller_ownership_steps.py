"""Steps for chat/chat_thread_seller_ownership.feature (change engagement-side-integrity).

Black box through the gateway with real users. Shared givens (`a seller "S" with a listing "L"`,
`a buyer "B"`) come from content_erasure_steps.
"""

from __future__ import annotations

from pytest_bdd import given, parsers, then, when

from tests.e2e.support import oic_order_support as s

CHAT = "/platform.chat.v1.ChatService"


def _cso(oic) -> dict:
    return oic.data.setdefault("cso", {})


def _actor(oic, name: str) -> s.Actor:
    return oic.actors[name]


def _listing_id(oic, listing: str) -> str:
    return oic.listings[listing]["id"]


def _threads(oic, name: str) -> list[dict]:
    body = s.ok(s.post(oic, _actor(oic, name), CHAT, "ListThreads", {"page": {"pageSize": 100}}))
    return body.get("threads", [])


def _messages(oic, name: str, thread_id: str) -> list[dict]:
    body = s.ok(
        s.post(
            oic,
            _actor(oic, name),
            CHAT,
            "GetThreadMessages",
            {"threadId": thread_id, "page": {"pageSize": 100}},
        )
    )
    return body.get("messages", [])


def _open(oic, buyer: str, seller_id: str, listing_id: str | None):
    body = {"sellerId": seller_id}
    if listing_id is not None:
        body["listingId"] = listing_id
    resp = s.post(oic, _actor(oic, buyer), CHAT, "GetOrCreateThread", body)
    _cso(oic)["resp"] = resp
    return resp


@when(parsers.parse('"{buyer}" opens a thread with "{seller}" on "{listing}"'))
def cso_open(oic, buyer: str, seller: str, listing: str) -> None:
    _open(oic, buyer, _actor(oic, seller).user_id, _listing_id(oic, listing))


@when(parsers.parse('"{buyer}" opens a thread naming "{other}" as seller on "{listing}"'))
def cso_open_other(oic, buyer: str, other: str, listing: str) -> None:
    _open(oic, buyer, _actor(oic, other).user_id, _listing_id(oic, listing))


@when(parsers.parse('"{buyer}" opens a thread with "{seller}" without a listing'))
def cso_open_no_listing(oic, buyer: str, seller: str) -> None:
    _open(oic, buyer, _actor(oic, seller).user_id, None)


@given(parsers.parse('"{buyer}" has a thread with "{seller}" on "{listing}"'))
def cso_has_thread(oic, buyer: str, seller: str, listing: str) -> None:
    resp = _open(oic, buyer, _actor(oic, seller).user_id, _listing_id(oic, listing))
    _cso(oic)["tid"] = s.ok(resp)["thread"]["id"]


@when(parsers.parse('"{buyer}" sends a message of {n:d} characters in that thread'))
def cso_send(oic, buyer: str, n: int) -> None:
    _cso(oic)["resp"] = s.post(
        oic,
        _actor(oic, buyer),
        CHAT,
        "SendMessage",
        {"threadId": _cso(oic)["tid"], "content": "x" * n},
    )


@then(parsers.parse('the thread is created with seller "{seller}" and listing "{listing}"'))
def cso_created(oic, seller: str, listing: str) -> None:
    thread = s.ok(_cso(oic)["resp"])["thread"]
    assert thread.get("id"), thread
    assert thread.get("sellerId") == _actor(oic, seller).user_id, thread
    assert thread.get("listingId") == _listing_id(oic, listing), thread
    _cso(oic)["tid"] = thread["id"]


@then(parsers.parse('"{buyer}" and "{seller}" both list the thread'))
def cso_both_list(oic, buyer: str, seller: str) -> None:
    tid = _cso(oic)["tid"]
    for name in (buyer, seller):
        assert any(t.get("id") == tid for t in _threads(oic, name)), f"{name} does not list {tid}"


@then(parsers.parse('the chat call is refused with code "{code}"'))
def cso_refused(oic, code: str) -> None:
    got = s.code_of(_cso(oic)["resp"])
    assert got == code, f"want {code}, got {got}: {_cso(oic)['resp'].text[:300]}"


@then("the chat call succeeds")
def cso_succeeds(oic) -> None:
    s.ok(_cso(oic)["resp"])


@then(parsers.parse('"{name}" lists no thread'))
def cso_no_thread(oic, name: str) -> None:
    assert _threads(oic, name) == []


@then(parsers.parse("that thread holds {n:d} messages"))
def cso_holds(oic, n: int) -> None:
    got = _messages(oic, "B", _cso(oic)["tid"])
    assert len(got) == n, got
