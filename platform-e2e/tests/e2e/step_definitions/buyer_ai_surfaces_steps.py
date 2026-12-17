"""Steps for frontend/buyer_ai_surfaces.feature (change buyer-ai-surfaces-ui).

Black box: the assistant page is driven in a real browser (team-ai in mock mode); the Server Action
traffic, the stream route and the beacons sent to /api/track are what is asserted.
"""

from __future__ import annotations

import base64
import json
import os
import re
import subprocess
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
from tests.e2e.flows import stop_container
from tests.e2e.support import ai_events_support as ai
from tests.e2e.support import eval_stack as st
from tests.e2e.support import labeler_role_support as lr
from tests.e2e.support.world import World

_PLACEMENT = "assistant.suggestions"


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
    actions: list[str] = []
    streams: list[str] = []
    bodies: list[str] = []
    x = _x(world)
    x.update(ai_action_urls=actions, ai_stream_urls=streams, ai_action_bodies=bodies)

    def on_request(request) -> None:  # noqa: ANN001
        if "/api/assistant/stream" in request.url:
            streams.append(request.url)
        elif (
            request.method == "POST"
            and "/assistant" in request.url
            and "next-action" in request.headers
            and (request.post_data or "[]") != "[]"
        ):
            actions.append(request.url)

    def on_route(route) -> None:  # noqa: ANN001
        req = route.request
        if req.method == "POST" and "next-action" in req.headers and (req.post_data or "[]") != "[]":
            response = route.fetch()
            bodies.append(_utf8(response.body().decode("utf-8", errors="replace")))
            route.fulfill(response=response)
        else:
            route.continue_()

    world.page.on("request", on_request)
    world.page.route("**/assistant*", on_route)


@when(parsers.parse('the buyer opens the assistant page and asks "{question}"'))
def open_and_ask(world: World, question: str) -> None:
    ensure_answerable(world, question)
    goto_streamed(world.page, f"{_base(world)}/assistant")
    _ask(world, question)
    expect(_cards(world).first).to_be_visible(timeout=timeouts.LONG)
    _x(world)["ai_reply_text"] = _assistant(world).ai_replies.last.inner_text()
    world.page.wait_for_timeout(1_000)


@then("the assistant page made exactly 1 assistant action request and 0 stream requests")
def one_call_no_stream(world: World) -> None:
    x = _x(world)
    assert len(x["ai_action_urls"]) == 1, x["ai_action_urls"]
    assert not x["ai_stream_urls"], x["ai_stream_urls"]


@then("the assistant bubble text equals the reply text of that response")
def bubble_equals_reply(world: World) -> None:
    x = _x(world)
    body = "\n".join(_action_bodies(world))
    lines = [ln.strip() for ln in x["ai_reply_text"].splitlines() if len(ln.strip()) >= 12]
    assert lines, "the assistant bubble has no text"
    first = lines[0]
    encoded = json.dumps(first, ensure_ascii=False)[1:-1]
    assert first in body or encoded in body, f"bubble line {first!r} is not part of the unary response {[b[:200] for b in _action_bodies(world)]}"


@when(parsers.parse('a client posts to "{path}"'))
def client_posts(world: World, path: str) -> None:
    resp = world.context.request.post(f"{_base(world)}{path}", data={"messages": []})
    _x(world)["post_status"] = resp.status


@then(parsers.parse("the response status is {status:d}"))
def status_is(world: World, status: int) -> None:
    assert _x(world)["post_status"] == status, _x(world)["post_status"]


def _impressions(world: World) -> list[dict]:
    return [b for b in ai.all_beacons(world) if b.get("type") == "impression"]


def _wait_impressions(world: World) -> list[dict]:
    deadline = 15_000
    waited = 0
    while waited < deadline:
        found = [i for i in _impressions(world) if i.get("placementId") == _PLACEMENT]
        if found:
            break
        world.page.wait_for_timeout(500)
        waited += 500
    world.page.wait_for_timeout(int(ai.SETTLE_S * 1000))
    return [i for i in _impressions(world) if i.get("placementId") == _PLACEMENT]


@then(parsers.parse('every assistant card has an impression beacon with placement "{placement}"'))
def card_impressions(world: World, placement: str) -> None:
    found = _wait_impressions(world)
    cards = _cards(world).count()
    assert cards >= 1 and len(found) == cards, f"{len(found)} impressions for {cards} cards"
    assert all(i.get("placementId") == placement for i in found)


@then(
    "every assistant impression carries an impressionId equal to the reply request id and a "
    "non-empty modelVersion"
)
def impressions_provenance(world: World) -> None:
    found = _wait_impressions(world)
    ids = {i.get("impressionId") for i in found}
    assert len(ids) == 1 and all(ids), ids
    body = "\n".join(_action_bodies(world))
    assert next(iter(ids)) in body, (
        f"impressionId {ids} is not in the {len(_x(world)['ai_action_bodies'])} reply bodies: {body[:300]!r}"
    )
    assert all(i.get("modelVersion") for i in found), found


@then("the assistant impression positions are 1 up to the number of cards")
def positions(world: World) -> None:
    found = _wait_impressions(world)
    got = sorted(int(i.get("position", 0)) for i in found)
    assert got == list(range(1, len(found) + 1)), got


def _entry(world: World):  # noqa: ANN202
    return world.page.locator("main a[href='/assistant']").first


@when("a visitor opens the home page")
def open_home(world: World) -> None:
    goto_streamed(world.page, f"{_base(world)}/")


@then(parsers.parse('the assistant entry is a link to "{href}"'))
def entry_is_link(world: World, href: str) -> None:
    expect(_entry(world)).to_be_visible(timeout=timeouts.NAVIGATION)
    assert _entry(world).get_attribute("href") == href


@when("the visitor activates the assistant entry")
def activate_entry(world: World) -> None:
    world.page.wait_for_timeout(1_500)
    _entry(world).click()


@then("the visitor lands on the assistant page")
def lands_assistant(world: World) -> None:
    expect(world.page).to_have_url(re.compile(r".*/assistant"), timeout=timeouts.NAVIGATION)


_HEX32 = re.compile(r"[0-9a-f]{32}")
_CONSENT_COOKIE = "agora_consent"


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
    ask_count = len(_x(world)["ai_action_urls"])

    def on_request(request) -> None:  # noqa: ANN001
        if request.method == "POST" and "next-action" in request.headers and "/assistant" in request.url:
            fb["requests"].append(request.post_data or "")

    def on_response(response) -> None:  # noqa: ANN001
        req = response.request
        if req.method == "POST" and "next-action" in req.headers and "/assistant" in req.url:
            fb["responses"].append(response)

    fb["asks_before"] = ask_count
    world.page.on("request", on_request)
    world.page.on("response", on_response)
    return fb


def _feedback_calls(world: World) -> list[tuple[str, tuple[int, str]]]:
    fb = _x(world)["fb_calls"]
    return list(zip(fb["requests"], [(r.status, _text_of(r)) for r in fb["responses"]], strict=False))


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


@given("the buyer has withdrawn analytics consent")
def withdraw_consent(world: World) -> None:
    _x(world)["consent_withdrawn"] = True
    world.context.add_cookies(
        [
            {
                "name": _CONSENT_COOKIE,
                "value": f"v=1&a=0&m=0&p=0&ts={int(time.time())}",
                "url": world.settings.base_url,
            }
        ]
    )


@given("team-eval is stopped")
def team_eval_stopped(world: World) -> None:
    name = os.getenv("EVAL_CONTAINER", "agora-team-eval-svc")
    world.add_cleanup(stop_container(name))
    _x(world)["team_eval_stopped"] = True


@then(
    "the latest assistant reply shows exactly 1 thumbs up button and 1 thumbs down button, "
    "both enabled and none pressed"
)
def thumbs_present(world: World) -> None:
    up, down = _thumbs(world, "up"), _thumbs(world, "down")
    expect(up).to_have_count(1, timeout=timeouts.DEFAULT)
    expect(down).to_have_count(1, timeout=timeouts.DEFAULT)
    expect(up).to_be_enabled()
    expect(down).to_be_enabled()
    expect(up).to_have_attribute("aria-pressed", "false")
    expect(down).to_have_attribute("aria-pressed", "false")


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


def _buyer_sub(world: World) -> str:
    return _buyer_session(world)[0]


def _ensure_snapshot(world: World) -> None:
    if _x(world).get("team_eval_stopped"):
        return
    if not _x(world).get("consent_withdrawn"):
        consent = lr.record_consent(_buyer_session(world)[1], True)
        assert consent.status_code == 200, f"RecordConsent {consent.status_code}: {consent.text[:300]}"
    request_id = _latest_request_id(world)
    st.psql(
        "INSERT INTO eval_trace_snapshots (trace_id, request_id, user_hmac) "
        f"SELECT {st.sql_lit('fe-trace-' + request_id)}, {st.sql_lit(request_id)}, "
        f"{st.sql_lit(st.hmac_user_of(_buyer_sub(world)))} "
        f"WHERE NOT EXISTS (SELECT 1 FROM eval_trace_snapshots WHERE request_id = {st.sql_lit(request_id)})"
    )


@when(parsers.parse("the buyer clicks thumbs {which} under the latest assistant reply"))
def click_thumbs(world: World, which: str) -> None:
    _ensure_snapshot(world)
    _record_feedback(world)
    _x(world)["text_before_vote"] = _assistant(world).body_text()
    button = _thumbs(world, which)
    expect(button).to_have_count(1, timeout=timeouts.DEFAULT)
    button.click()
    _wait_feedback(world)
    world.page.wait_for_timeout(1_000)


@when(
    parsers.parse(
        "the buyer clicks thumbs {which} under the latest assistant reply "
        "before team-eval has snapshotted it"
    )
)
def click_thumbs_early(world: World, which: str) -> None:
    consent = lr.record_consent(_buyer_session(world)[1], True)
    assert consent.status_code == 200, f"RecordConsent {consent.status_code}"
    request_id = _latest_request_id(world)
    _record_feedback(world)
    button = _thumbs(world, which)
    expect(button).to_have_count(1, timeout=timeouts.DEFAULT)
    snapshots = int(
        _eval_psql(
            "SELECT count(*) FROM eval_trace_snapshots "
            f"WHERE request_id = {st.sql_lit(request_id)}"
        )
    )
    assert snapshots == 0, "the reply was snapshotted before the buyer could vote early"
    button.click()
    _wait_feedback(world)
    world.page.wait_for_timeout(1_000)


@when("team-eval snapshots the latest reply")
def snapshot_latest(world: World) -> None:
    _ensure_snapshot(world)


@then(
    parsers.parse(
        "within {seconds:d} seconds a buyer_thumb PASS label exists for the latest reply request id"
    )
)
def buyer_thumb_pass_within(world: World, seconds: int) -> None:
    request_id = _latest_request_id(world)
    deadline = time.monotonic() + seconds
    got = ""
    while time.monotonic() < deadline:
        got = _eval_psql(
            "SELECT upper(l.verdict::text) FROM eval_labels l "
            "JOIN eval_trace_snapshots t ON t.trace_id = l.trace_id "
            f"WHERE l.source = 'buyer_thumb' AND t.request_id = {st.sql_lit(request_id)}"
        )
        if got:
            break
        time.sleep(1)
    assert got == "PASS", f"buyer_thumb labels for {request_id}: {got!r}"


@then("the thumbs up button is pressed")
def up_pressed(world: World) -> None:
    expect(_thumbs(world, "up")).to_have_attribute("aria-pressed", "true", timeout=timeouts.DEFAULT)


@then("the thumbs up button is not pressed")
def up_not_pressed(world: World) -> None:
    expect(_thumbs(world, "up")).to_have_attribute("aria-pressed", "false", timeout=timeouts.DEFAULT)


@then("the feedback call for the latest reply request id was answered with status 200 and stored true")
def feedback_answered(world: World) -> None:
    request_id = _latest_request_id(world)
    calls = _feedback_calls(world)
    assert len(calls) == 1, calls
    request, (status, body) = calls[0]
    assert json.loads(request) == [request_id, True], request
    assert status == 200, status
    assert '"ok":true' in body.replace(" ", ""), body


def _eval_psql(sql: str) -> str:
    container = os.getenv("POSTGRES_CONTAINER", "agora-postgres-1")
    proc = subprocess.run(
        ["docker", "exec", container, "psql", "-U", "postgres", "-d", "eval_db",
         "-v", "ON_ERROR_STOP=1", "-At", "-c", sql],
        capture_output=True, text=True, timeout=90,
    )  # fmt: skip
    assert proc.returncode == 0, f"eval_db psql failed: {proc.stderr.strip()[:400]}"
    return proc.stdout.strip()


@then("a covert label exists for the latest reply request id")
def covert_label_exists(world: World) -> None:
    request_id = _latest_request_id(world)
    deadline = time.monotonic() + 15
    count = 0
    while time.monotonic() < deadline:
        count = int(
            _eval_psql(
                "SELECT count(*) FROM eval_labels l JOIN eval_trace_snapshots t ON t.trace_id = l.trace_id "
                f"WHERE l.mode = 'covert' AND t.request_id = '{request_id}'"
            )
        )
        if count:
            break
        time.sleep(1)
    assert count >= 1, f"no covert label stored for {request_id}"


@then(
    "the feedback call carries request id equal to the impressionId of the reply beacons and "
    "helpful false"
)
def feedback_matches_impression(world: World) -> None:
    found = _wait_impressions(world)
    ids = {i.get("impressionId") for i in found}
    assert len(ids) == 1 and all(ids), ids
    impression_id = next(iter(ids))
    calls = _feedback_calls(world)
    assert len(calls) == 1, calls
    assert json.loads(calls[0][0]) == [impression_id, False], calls[0][0]


@then(parsers.parse("the latest assistant reply shows {n:d} thumbs buttons"))
def zero_thumbs(world: World, n: int) -> None:
    expect(_thumbs(world, "up")).to_have_count(n, timeout=timeouts.DEFAULT)
    expect(_thumbs(world, "down")).to_have_count(n)


@then("no feedback call was made")
def no_feedback_call(world: World) -> None:
    world.page.wait_for_timeout(1_000)
    assert len(_x(world)["ai_action_urls"]) == 1, _x(world)["ai_action_urls"]


@then("the assistant page shows no alert and no new text")
def silent(world: World) -> None:
    page = _assistant(world)
    expect(page.alerts).to_have_count(0)
    assert page.body_text() == _x(world)["text_before_vote"]
