"""Steps for tracking/ai_interaction_events.feature (frontend-ai-interaction-events).

Black box: the AI surfaces are driven through the real pages (team-ai in mock mode); the outcome is
the set of `ai_interaction` beacons the browser sends to /api/track (support/ai_events_support.py).
"""

from __future__ import annotations

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages import AssistantPage, SellerNewListingPage
from tests.e2e.support import ai_events_support as ai
from tests.e2e.support import srm_support as srm
from tests.e2e.support.apps import app_url
from tests.e2e.support.world import World

_QUESTION = "Tìm laptop dưới 20 triệu"


def _x(world: World) -> dict:
    return world.state.extra


def _base(world: World) -> str:
    return world.settings.base_url.rstrip("/")


# ── Setup ────────────────────────────────────────────────────────────────
@given("the browser records AI beacons")
def browser_records(world: World) -> None:
    ai.start_recording(world)


# ── Assistant ────────────────────────────────────────────────────────────
def _assistant(world: World) -> AssistantPage:
    return AssistantPage(world.page)


def _ask(world: World, question: str) -> None:
    page = _assistant(world)
    page.wait_until_interactive(page.chat_input)
    page.chat_input.fill(question)
    expect(page.send_button).to_be_enabled(timeout=timeouts.DEFAULT)
    page.send_button.click()


def _cards(world: World):  # noqa: ANN202
    return world.page.get_by_role("link", name="Xem Ngay")


def ensure_answerable(world: World, question: str) -> None:
    """Publish an in-stock listing titled with the question, cheap enough for any price cap, and
    wait until search returns it, so the assistant has a product to ground its answer on."""
    label = f"ai-{len(srm.ctx(world).listings)}"
    srm.create_listing(world, label, stock=5, title_suffix=question, price=100_000)
    srm.wait_indexed(world, label)


def _open_assistant_and_ask(world: World, question: str) -> None:
    ensure_answerable(world, question)
    goto_streamed(world.page, f"{_base(world)}/assistant")
    _ask(world, question)
    expect(_cards(world).first).to_be_visible(timeout=timeouts.LONG)
    _x(world)["ai_reply_text"] = _assistant(world).ai_replies.last.inner_text()


@when("the buyer asks the assistant for a product and a product card is shown")
@when("the guest asks the assistant for a product and a product card is shown")
def ask_for_product(world: World) -> None:
    _open_assistant_and_ask(world, _QUESTION)


@when(parsers.parse('the buyer asks the assistant "{question}" and a product card is shown'))
def ask_with_marker(world: World, question: str) -> None:
    _open_assistant_and_ask(world, question)


# ── Generic event assertions ─────────────────────────────────────────────
@then(parsers.parse('exactly {n:d} "{surface}" "{action}" AI events are captured'))
def exactly_n(world: World, n: int, surface: str, action: str) -> None:
    found = ai.settled(world, n, surface, action)
    assert (
        len(found) == n
    ), f"expected {n} {surface}/{action}, got {len(found)}: {ai.describe(found)}"


@then(parsers.parse('at least {n:d} "{surface}" "{action}" AI events are captured'))
def at_least_n(world: World, n: int, surface: str, action: str) -> None:
    found = ai.wait_for(world, n, surface, action)
    assert len(found) >= n, f"expected >= {n} {surface}/{action}, got {len(found)}"


@then("every /api/track batch holding an ai_interaction beacon was answered 2xx by the gateway")
def collector_accepted(world: World) -> None:
    ai.settled(world, 1, "assistant", "shown")
    answered = [s for s in _x(world)["ai_statuses"] if s["has_ai"] or not s["body"]]
    assert answered, "no /api/track response was observed"
    bad = [s["status"] for s in answered if not 200 <= s["status"] < 300]
    assert not bad, f"gateway answered {bad} to batches holding ai_interaction beacons"


@then(parsers.parse('no captured beacon body contains "{marker}" or the assistant reply text'))
def no_free_text(world: World, marker: str) -> None:
    reply = _x(world).get("ai_reply_text", "")
    reply_lines = [ln.strip() for ln in reply.splitlines() if len(ln.strip()) >= 12]
    assert reply_lines, "the assistant reply text was not captured"
    bodies = [s["body"] for s in _x(world)["ai_statuses"]]
    bodies += [str(b) for b in ai.all_beacons(world)]
    for body in bodies:
        assert marker not in body, f"beacon body leaks the prompt: {body[:200]}"
        for line in reply_lines:
            assert line not in body, f"beacon body leaks reply text: {line}"


@then("every captured AI event has exactly the keys surface and action in its properties")
def exact_keys(world: World) -> None:
    events = ai.ai_events(world)
    assert events, "no ai_interaction beacon captured"
    for e in events:
        assert set((e.get("properties") or {}).keys()) == ai.ALLOWED_KEYS, ai.describe([e])


# ── Response provenance in wire fields ───────────────────────────────────
def _provenance_events(world: World, surface: str, action: str) -> list[dict]:
    found = ai.ai_events(world, surface, action)
    assert found, f"no {surface}/{action} event captured"
    return found


@then(
    parsers.parse(
        'every captured "{surface}" "{action}" AI event carries an impressionId equal to the reply request id'
    )
)
def carries_reply_request_id(world: World, surface: str, action: str) -> None:
    ai.settled(world, 1, surface, action)
    ids = {e.get("impressionId") for e in _provenance_events(world, surface, action)}
    assert ids and all(ids), f"missing impressionId on {surface}/{action}: {ids}"
    bodies = _x(world).get("ai_action_bodies", [])
    assert bodies, "no assistant response body was recorded"
    joined = "\n".join(bodies)
    for rid in ids:
        assert rid in joined, f"impressionId {rid!r} is not the request id of any assistant reply"


@then(
    parsers.parse('every captured "{surface}" "{action}" AI event carries a non-empty modelVersion')
)
def carries_model_version(world: World, surface: str, action: str) -> None:
    found = _provenance_events(world, surface, action)
    assert all(e.get("modelVersion") for e in found), ai.describe(found)


@then(
    parsers.parse(
        'no captured "{surface}" AI event has impressionId or modelVersion in its properties'
    )
)
def provenance_not_in_properties(world: World, surface: str) -> None:
    for e in ai.ai_events(world, surface):
        keys = set((e.get("properties") or {}).keys())
        assert keys == ai.ALLOWED_KEYS, ai.describe([e])


# ── Seller chat copilot ──────────────────────────────────────────────────
# ── Magic Listing ────────────────────────────────────────────────────────
def _form(world: World) -> SellerNewListingPage:
    return SellerNewListingPage(world.page)


@when("the seller opens the new listing form for Magic Listing")
def open_form(world: World) -> None:
    goto_streamed(world.page, app_url(world.settings, "/seller/new"))
    form = _form(world)
    expect(form.title_input).to_be_visible(timeout=timeouts.NAVIGATION)
    form.wait_until_interactive(form.title_input)
    form.title_input.fill("Laptop Dell XPS 13 9340 Chính Hãng")


@when("the seller generates a Magic Listing draft")
def generate(world: World) -> None:
    form = _form(world)
    expect(form.magic_generate).to_be_enabled(timeout=timeouts.DEFAULT)
    n = _x(world).get("ai_drafts", 0)
    form.magic_generate.click()
    expect(form.magic_suggestion).to_be_visible(timeout=timeouts.LONG)
    _x(world)["ai_drafts"] = n + 1
    world.page.wait_for_timeout(500)


# ── PDP review summary ───────────────────────────────────────────────────


def _summary(world: World):  # noqa: ANN202
    return world.page.get_by_test_id("ai-review-summary")


@when("the page is resized and left idle")
def resized(world: World) -> None:
    world.page.set_viewport_size({"width": 900, "height": 700})
    world.page.set_viewport_size({"width": 1280, "height": 800})
    world.page.wait_for_timeout(1_500)
