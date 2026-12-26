"""Steps for frontend/buyer_ai_surfaces.feature (change buyer-ai-surfaces-ui).

Black box: the assistant page is driven in a real browser (ai in mock mode); the Server Action
traffic, the stream route and the beacons sent to /api/track are what is asserted.
"""

from __future__ import annotations

import base64
import json
import re
import time

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from tests.e2e.step_definitions.ai_interaction_steps import (
    _ask,
    _assistant,
    _cards,
    _x,
    ensure_answerable,
)
from tests.e2e.support import labeler_role_support as lr
from tests.e2e.support import user_enforcement_support as ue
from tests.e2e.support.world import World

RECORD_FEEDBACK = "/platform.eval.v1.FeedbackService/RecordAssistantFeedback"


def _base(world: World) -> str:
    return world.settings.base_url.rstrip("/")


def _utf8(text: str) -> str:
    """The Server Action body has no charset, so the driver can hand back UTF-8 bytes read as
    Windows-1252 or Latin-1; undo that when it happened."""
    raw = bytearray()
    for ch in text:
        try:
            raw += ch.encode("cp1252")
        except UnicodeEncodeError:
            if ord(ch) > 0xFF:
                return text
            raw.append(ord(ch))
    try:
        return raw.decode("utf-8")
    except UnicodeDecodeError:
        return text


@given("the browser records assistant replies")
def records_replies(world: World) -> None:
    bodies: list[str] = []
    _x(world)["ai_action_bodies"] = bodies

    def on_route(route) -> None:  # noqa: ANN001
        req = route.request
        if (
            req.method == "POST"
            and "next-action" in req.headers
            and (req.post_data or "[]") != "[]"
        ):
            response = route.fetch()
            bodies.append(_utf8(response.body().decode("utf-8", errors="replace")))
            route.fulfill(response=response)
        else:
            route.continue_()

    world.page.route("**/assistant*", on_route)


@when(parsers.parse('the buyer opens the assistant page and asks "{question}"'))
def open_and_ask(world: World, question: str) -> None:
    ensure_answerable(world, question)
    goto_streamed(world.page, f"{_base(world)}/assistant")
    _ask(world, question)
    expect(_cards(world).first).to_be_visible(timeout=timeouts.LONG)
    world.page.wait_for_timeout(1_000)


_HEX32 = re.compile(r"[0-9a-f]{32}")


def _thumbs(world: World, which: str):  # noqa: ANN202
    page = _assistant(world)
    return page.thumbs_up if which == "up" else page.thumbs_down


def _latest_request_id(world: World) -> str:
    bodies = [b for b in _action_bodies(world) if "replyText" in b]
    assert bodies, "no assistant reply was recorded"
    found = _HEX32.findall(bodies[-1])
    assert found, f"the latest assistant reply carries no request id: {[b[:300] for b in bodies]}"
    return found[0]


def _record_feedback(world: World) -> dict:
    fb = _x(world).setdefault("fb_calls", {"requests": [], "responses": []})
    if _x(world).get("fb_listening"):
        return fb
    _x(world)["fb_listening"] = True

    def on_request(request) -> None:  # noqa: ANN001
        if (
            request.method == "POST"
            and "next-action" in request.headers
            and "/assistant" in request.url
        ):
            fb["requests"].append(request.post_data or "")

    def on_response(response) -> None:  # noqa: ANN001
        req = response.request
        if req.method == "POST" and "next-action" in req.headers and "/assistant" in req.url:
            fb["responses"].append(response)

    world.page.on("request", on_request)
    world.page.on("response", on_response)
    return fb


def _feedback_calls(world: World) -> list[tuple[str, tuple[int, str]]]:
    fb = _x(world)["fb_calls"]
    return list(
        zip(fb["requests"], [(r.status, _text_of(r)) for r in fb["responses"]], strict=False)
    )


def _text_of(response) -> str:  # noqa: ANN001
    try:
        return _utf8(response.body().decode("utf-8", errors="replace"))
    except Exception as exc:  # noqa: BLE001
        return f"<body unavailable: {exc}>"


def _action_bodies(world: World) -> list[str]:
    return list(_x(world)["ai_action_bodies"])


def _wait_feedback(world: World, n: int = 1) -> None:
    deadline = time.monotonic() + 15
    while time.monotonic() < deadline:
        if len(_x(world)["fb_calls"]["responses"]) >= n:
            return
        world.page.wait_for_timeout(250)


def _buyer_session(world: World) -> tuple[str, str]:
    for cookie in world.context.cookies():
        parts = cookie["value"].split(".")
        if len(parts) == 3:
            try:
                padded = parts[1] + "=" * (-len(parts[1]) % 4)
                sub = json.loads(base64.urlsafe_b64decode(padded)).get("sub")
            except ValueError:
                continue
            if sub:
                return sub, cookie["value"]
    raise AssertionError("no signed-in buyer session cookie in the browser")


@when(parsers.parse("the buyer clicks thumbs {which} under the latest assistant reply"))
def click_thumbs(world: World, which: str) -> None:
    consent = lr.record_consent(_buyer_session(world)[1], True)
    assert consent.status_code == 200, f"RecordConsent {consent.status_code}: {consent.text[:300]}"
    _record_feedback(world)
    _x(world)["text_before_vote"] = _assistant(world).body_text()
    button = _thumbs(world, which)
    expect(button).to_have_count(1, timeout=timeouts.DEFAULT)
    button.click()
    _wait_feedback(world)
    world.page.wait_for_timeout(1_000)


@then("the feedback call for the latest reply request id was answered as a success")
def feedback_answered(world: World) -> None:
    request_id = _latest_request_id(world)
    calls = _feedback_calls(world)
    assert len(calls) == 1, calls
    request, (status, body) = calls[0]
    assert json.loads(request) == [request_id, True], request
    assert status == 200, status
    assert '"ok":true' in body.replace(" ", ""), body


@then("eval stores the vote of that buyer for the latest reply request id")
def vote_is_stored(world: World) -> None:
    body = {"requestId": _latest_request_id(world), "helpful": True}
    resp = ue.call(RECORD_FEEDBACK, body, _buyer_session(world)[1])
    assert resp.status_code == 200, f"{resp.status_code}: {resp.text[:300]}"
    assert resp.json().get("stored") is True, resp.text


@then(parsers.parse('the gateway refuses that buyer the eval review queue with "{code}"'))
def gateway_refuses_review_queue(world: World, code: str) -> None:
    token = _buyer_session(world)[1]
    resp = ue.call("/platform.eval.v1.EvalAdminService/ListReviewItems", {}, token)
    assert (resp.status_code, ue.code_of(resp)) == (403, code), resp.text
