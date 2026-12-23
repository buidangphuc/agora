"""Step definitions for Group C: Listing Delete, Notification Badge, Chat Thread, AI Copilot, Reviews & Payout."""

from __future__ import annotations

from uuid import uuid4

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from src.constants import PageName, timeouts
from src.utils import get_test_data_manager
from tests.e2e.flows import (
    login_via_api,
)
from tests.e2e.support.world import World


@given("a seller owns a listing")
def seller_owns_listing(world: World) -> None:
    seller = world.state.seeded_seller or get_test_data_manager().get_user_by_role("seller")
    login_via_api(world, seller)
    assert world.state.listing and world.state.listing.listing_id, "Listing must exist"


@given("a buyer is viewing a seller's product")
def buyer_viewing_seller_product(world: World) -> None:
    buyer = world.state.extra.get("seeded_buyer") or get_test_data_manager().get_user_by_role(
        "buyer"
    )
    login_via_api(world, buyer)
    listing = world.state.listing
    if listing:
        world.navigate_to(PageName.LISTING_DETAIL, listing_id=listing.listing_id)


@when("the buyer opens chat and sends a message")
def buyer_opens_chat_and_sends_message(world: World) -> None:
    text = f"Xin chào shop, sản phẩm này còn hàng không? {uuid4().hex[:8]}"
    world.state.extra["chat_text"] = text
    world.page.get_by_role("button", name="Chat với người bán").first.click()
    chat_input = world.page.get_by_placeholder("Nhập nội dung tin nhắn trao đổi...")
    expect(chat_input).to_be_visible(timeout=timeouts.DEFAULT)
    chat_input.fill(text)
    chat_input.press("Enter")


@then("the message appears in the thread history")
def message_appears_in_thread_history(world: World) -> None:
    message = world.page.get_by_role("main").get_by_text(world.state.extra["chat_text"])
    expect(message.first).to_be_visible(timeout=timeouts.DEFAULT)
    world.page.reload()
    expect(message.first).to_be_visible(timeout=timeouts.DEFAULT)


@given("a seller is in a buyer conversation")
def seller_in_buyer_conversation(world: World) -> None:
    seller = world.state.seeded_seller or get_test_data_manager().get_user_by_role("seller")
    login_via_api(world, seller)
    world.navigate_to(PageName.CHAT)


@when("the seller invokes the copilot")
def seller_invokes_copilot(world: World) -> None:
    res = world.service_factory.ai.chat_copilot(
        "San pham nay co san giao ngay khong?", product_context="Dien thoai"
    )
    world.state.extra["copilot_res"] = res


@then("a suggested reply is drafted")
def suggested_reply_is_drafted(world: World) -> None:
    res = world.state.extra.get("copilot_res", {})
    replies = res.get("quick_replies", []) or res.get("suggested_replies", [])
    assert len(replies) > 0 or res.get("reply") is not None
