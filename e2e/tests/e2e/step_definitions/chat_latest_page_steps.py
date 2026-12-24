"""Steps for chat/chat_latest_page.feature.

The messages are sent through the gateway by the two participants; the conversation is read in the
buyer app. The thread is opened by the shared step of chat_seller_ownership_steps.
"""

from __future__ import annotations

from playwright.sync_api import Locator, expect
from pytest_bdd import parsers, then, when

from src.constants import PageName, timeouts
from tests.e2e.flows.auth_flow import session_cookies
from tests.e2e.step_definitions.chat_seller_ownership_steps import CHAT
from tests.e2e.support import oic_order_support as s
from tests.e2e.support.world import World


def _thread_id(oic) -> str:
    thread = s.ok(oic.data["cso"]["resp"]).get("thread") or {}
    assert thread.get("id"), oic.data["cso"]["resp"].text
    return thread["id"]


def _message(world: World, number: int) -> Locator:
    main = world.page.get_by_role("main")
    return main.get_by_text(f"Tin nhắn số {number}", exact=True)


@when(parsers.parse('"{name}" sends messages {first:d} to {last:d} in the thread'))
def send_messages(oic, name: str, first: int, last: int) -> None:
    for number in range(first, last + 1):
        body = {"threadId": _thread_id(oic), "content": f"Tin nhắn số {number}"}
        s.ok(s.post(oic, oic.actors[name], CHAT, "SendMessage", body))


@when(parsers.parse('"{name}" opens the conversation in the buyer app'))
def open_conversation(oic, world: World, name: str) -> None:
    world.context.add_cookies(session_cookies(world.settings, oic.actors[name].token))
    world.navigate_to(PageName.CHAT)


@when("the reader asks for older messages")
def load_older(world: World) -> None:
    button = world.page.get_by_role("button", name="Xem tin nhắn cũ hơn")
    world.current_page.wait_until_interactive(button)
    button.click()


@then(parsers.parse("the conversation shows message {number:d}"))
def shows_message(world: World, number: int) -> None:
    expect(_message(world, number)).to_be_visible(timeout=timeouts.DEFAULT)


@then(parsers.parse("the conversation does not show message {number:d}"))
def does_not_show_message(world: World, number: int) -> None:
    expect(_message(world, number)).to_have_count(0)
