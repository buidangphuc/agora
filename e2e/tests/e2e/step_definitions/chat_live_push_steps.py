"""Steps for chat/chat_live_push.feature (change chat-live-push)."""

from __future__ import annotations

from uuid import uuid4

from playwright.sync_api import expect
from pytest_bdd import parsers, then, when

from src.constants import timeouts
from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.step_definitions.chat_seller_ownership_steps import CHAT
from tests.e2e.support import oic_order_support as s
from tests.e2e.support.world import World


def _thread_id(oic) -> str:
    return s.ok(oic.data["cso"]["resp"])["thread"]["id"]


@when(
    parsers.parse(
        '"{name}" has the conversation open in the buyer app with its live stream connected'
    )
)
def conversation_open(world: World, oic, name: str) -> None:
    world.context.add_cookies(session_cookies(world.settings, oic.actors[name].token))
    with world.page.expect_response(
        lambda r: "/api/events/live" in r.url, timeout=timeouts.NAVIGATION
    ) as stream:
        world.page.goto(f"{world.settings.base_url.rstrip('/')}/chat?thread={_thread_id(oic)}")
    assert stream.value.status == 200, f"the live stream answered {stream.value.status}"


@when(parsers.parse('"{name}" sends a message in the thread'))
def message_sent(oic, name: str) -> None:
    text = f"live {uuid4().hex}"
    s.ok(
        s.post(
            oic,
            oic.actors[name],
            CHAT,
            "SendMessage",
            {"threadId": _thread_id(oic), "content": text},
        )
    )
    oic.data["live_text"] = text


@then(parsers.parse("the message shows in the open conversation within {seconds:d} seconds"))
def message_shows(world: World, oic, seconds: int) -> None:
    message = world.page.get_by_role("main").get_by_text(oic.data["live_text"])
    expect(message.first).to_be_visible(timeout=seconds * 1000)
