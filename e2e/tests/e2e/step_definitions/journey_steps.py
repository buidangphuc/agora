"""Steps of journeys/buyer_full_funnel_journey.feature, and the chat steps other features share."""

from __future__ import annotations

import re
import time

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from config.settings import get_settings
from src.api.services import AnalyticsService, BaseService
from src.constants import PageName, timeouts
from src.constants import gateway_endpoints as ep
from src.pages import (
    CartPage,
    CheckoutPage,
    ListingDetailPage,
    OrdersListPage,
    SearchPage,
)
from tests.e2e.support.voucher_scope_support import fresh_code, seed_shop_voucher
from tests.e2e.support.world import World

SETTINGS = get_settings()


# ============================================================================
# Journey 1: Buyer Full Funnel Journey
#
# Every step drives the running stack: the Next.js UI through Playwright and the
# gateway API for the read-backs, as the @needsBuyer account the browser is logged
# in as. Every Then reads state back from the system (see the feature file notes).
# ============================================================================

_INDEX_WAIT_SECONDS = 60
_FUNNEL_WAIT_SECONDS = 90
_FUNNEL_SETTLE_SECONDS = 3
# The served placement (recs-serving-safeguards: the storefront uses RecommendResponse.placement_id).


def _data_layer_events(world: World, name: str) -> list[dict]:
    events = world.page.evaluate("() => (window.dataLayer || []).filter((e) => e && e.event)")
    return [e for e in events if e.get("event") == name]


def _impression_item_ids(events: list[dict], placement: str | None = None) -> set[str]:
    ids = set()
    for event in events:
        for item in (event.get("ecommerce") or {}).get("items", []):
            if placement is None or item.get("item_list_id") == placement:
                ids.add(item.get("item_id"))
    return ids


def _card_listing_ids(cards) -> set[str]:  # noqa: ANN001
    hrefs = cards.evaluate_all("els => els.map((e) => e.getAttribute('href') || '')")
    return {h.rsplit("/", 1)[-1] for h in hrefs if h.startswith("/listing/")}


def _seeded_listing_id(world: World) -> str:
    listing = world.state.listing
    assert listing and listing.listing_id, "no seeded listing; tag the scenario @needsListing"
    return listing.listing_id


@then("a viewable impression event is emitted to the data layer for a home listing card")
def home_listing_card_impression(world: World) -> None:
    cards = world.page.locator('a[href^="/listing/"]')
    expect(cards.first).to_be_visible(timeout=timeouts.NAVIGATION)
    cards.first.scroll_into_view_if_needed()
    # The impression fires from an IntersectionObserver once the card is in view.
    world.page.wait_for_function(
        "() => (window.dataLayer || []).some((e) => e && e.event === 'view_item_list')",
        timeout=timeouts.DEFAULT,
    )
    ids = _impression_item_ids(_data_layer_events(world, "view_item_list"))
    on_page = _card_listing_ids(cards)
    assert ids, "view_item_list events carry no item"
    assert ids <= on_page, f"impression for a listing that is not on the page: {ids - on_page}"


@when("the buyer searches for the seeded listing and filters by its price range")
def buyer_searches_seeded_listing_and_filters_price(world: World) -> None:
    listing = world.state.listing
    listing_id = _seeded_listing_id(world)
    # The seeded title ends with a random number: a near-unique keyword on a shared stack.
    keyword = listing.title.split()[-1]
    index = world.service_factory.get(BaseService)
    deadline = time.time() + _INDEX_WAIT_SECONDS
    while True:
        hits = index.post(ep.SEARCH_LISTINGS, {"query": keyword}).get("hits") or []
        if listing_id in {h.get("listingId") for h in hits} or time.time() >= deadline:
            break
        time.sleep(2)
    assert listing_id in {h.get("listingId") for h in hits}, (
        f"seeded listing {listing_id} is not in the search index for {keyword!r} "
        f"after {_INDEX_WAIT_SECONDS}s"
    )
    world.state.search_term = keyword

    world.get_page(PageName.HOME).search_for(keyword)  # type: ignore[attr-defined]
    search: SearchPage = world.get_page(PageName.SEARCH)  # type: ignore[assignment]
    expect(search.results_wrapper).to_be_visible(timeout=timeouts.NAVIGATION)
    # Facet keys are "<min>-<max>" or "<min>+"; click the bucket the listing's price falls in.
    # The facet sidebar streams in after the results wrapper; reading the buckets before it
    # renders returned [] under -n 4 load, so wait for the first bucket first.
    expect(search.facet_group("price_ranges").locator("[data-key]").first).to_be_visible(
        timeout=timeouts.NAVIGATION
    )
    keys = (
        search.facet_group("price_ranges")
        .locator("[data-key]")
        .evaluate_all("els => els.map((e) => e.getAttribute('data-key'))")
    )
    price = listing.price
    in_range = []
    for key in keys:
        low, _, high = key.replace("+", "-").partition("-")
        if int(low) <= price and (not high or price < int(high)):
            in_range.append(key)
    assert in_range, f"no price facet bucket holds {price}: {keys}"
    key = in_range[0]
    search.facet_bucket(key).click()
    world.state.extra["price_bucket"] = key
    world.page.wait_for_url(
        re.compile(rf".*minPrice={key.split('-')[0].rstrip('+')}.*"), timeout=timeouts.NAVIGATION
    )


@then("the filtered search results include the seeded listing")
def filtered_results_include_seeded_listing(world: World) -> None:
    search: SearchPage = world.get_page(PageName.SEARCH)  # type: ignore[assignment]
    key = world.state.extra["price_bucket"]
    expect(search.facet_bucket(key)).to_have_attribute(
        "data-active", "true", timeout=timeouts.DEFAULT
    )
    link = search.results_wrapper.locator(f'a[href="/listing/{_seeded_listing_id(world)}"]').first
    expect(link).to_be_visible(timeout=timeouts.DEFAULT)
    assert search.result_count() > 0, "the filtered search rendered no results"


@when("the buyer opens the seeded listing from the search results")
def buyer_opens_seeded_listing_from_results(world: World) -> None:
    listing_id = _seeded_listing_id(world)
    search: SearchPage = world.get_page(PageName.SEARCH)  # type: ignore[assignment]
    search.results_wrapper.locator(f'a[href="/listing/{listing_id}"]').first.click()
    world.page.wait_for_url(re.compile(rf".*/listing/{listing_id}$"), timeout=timeouts.NAVIGATION)


@when("the buyer favorites the listing and generates a share link")
def buyer_favorites_and_shares(world: World) -> None:
    page = world.page
    page.get_by_role("button", name="Yêu thích", exact=True).first.click()
    expect(page.get_by_text("Đã thêm sản phẩm vào mục Yêu Thích")).to_be_visible(
        timeout=timeouts.DEFAULT
    )
    page.get_by_role("button", name=re.compile("Chia sẻ")).click()
    shown = page.get_by_text(re.compile(r"/s/[A-Za-z0-9_-]+$")).first
    expect(shown).to_be_visible(timeout=timeouts.DEFAULT)
    world.state.extra["share_url"] = shown.inner_text().strip()


@when("the buyer adds the listing to the cart and raises its quantity to 2")
def buyer_adds_listing_and_raises_quantity(world: World) -> None:
    detail: ListingDetailPage = world.get_page(PageName.LISTING_DETAIL)  # type: ignore[assignment]
    detail.add_to_cart_button.click()
    expect(world.page.get_by_text("Đã thêm 1 sản phẩm vào giỏ hàng")).to_be_visible(
        timeout=timeouts.DEFAULT
    )
    expect(world.page.locator('header a[href="/cart"]').first).to_contain_text(
        "1", timeout=timeouts.DEFAULT
    )
    cart: CartPage = world.navigate_to(PageName.CART)  # type: ignore[assignment]
    quantity = world.page.get_by_role("spinbutton", name=f"Số lượng: {world.state.listing.title}")
    expect(quantity).to_have_attribute("aria-valuenow", "1", timeout=timeouts.NAVIGATION)
    cart.increase_quantity_button.click()
    expect(quantity).to_have_attribute("aria-valuenow", "2", timeout=timeouts.DEFAULT)


@then("the cart holds 2 units of the listing")
def cart_holds_two_units(world: World) -> None:
    listing = world.state.listing
    cart = world.service_factory.cart.get_cart().get("cart", {})
    items = cart.get("items") or []
    assert len(items) == 1, f"expected one cart line, got {items}"
    line = items[0]
    assert line.get("listingId") == listing.listing_id, f"wrong cart line: {line}"
    assert int(line.get("quantity", 0)) == 2, f"cart quantity: {line}"
    assert int(line.get("unitPrice", 0)) == listing.price, f"cart unit price: {line}"
    subtotal = int(cart.get("subtotal", 0))
    assert subtotal == 2 * listing.price, f"cart subtotal {subtotal}"
    world.state.extra["subtotal"] = subtotal  # the voucher step compares against it

    page_cart: CartPage = world.get_page(PageName.CART)  # type: ignore[assignment]
    quantity = world.page.get_by_role("spinbutton", name=f"Số lượng: {listing.title}")
    expect(quantity).to_have_attribute("aria-valuenow", "2", timeout=timeouts.DEFAULT)
    shown = f"{subtotal:,}".replace(",", ".")  # the UI groups thousands with dots
    expect(page_cart.order_summary).to_contain_text(shown, timeout=timeouts.DEFAULT)


@given("the seller of the listing offers a 10 percent shop voucher")
def seller_offers_shop_voucher(world: World) -> None:
    code = seed_shop_voucher(_seller(world).token, fresh_code("FUNNEL"))
    world.state.extra["shop_voucher"] = code


@when("the buyer applies the seller's voucher at checkout")
def buyer_applies_shop_voucher(world: World) -> None:
    checkout: CheckoutPage = world.navigate_to(PageName.CHECKOUT)  # type: ignore[assignment]
    expect(checkout.stepper).to_be_visible(timeout=timeouts.NAVIGATION)
    checkout.continue_to("payment")
    slot = checkout.shop_voucher(_seller(world).user_id)
    slot.locator('input[name="voucher_code"]').fill(world.state.extra["shop_voucher"])
    slot.get_by_role("button", name="Áp dụng").click()


@when("the buyer confirms the order placement")
def buyer_confirms_order_placement(world: World) -> None:
    checkout: CheckoutPage = world.get_page(PageName.CHECKOUT)  # type: ignore[assignment]
    checkout.continue_to("confirm")  # the voucher stays in the URL across the steps
    expect(checkout.place_order_button).to_be_enabled(timeout=timeouts.DEFAULT)
    checkout.place_order_button.click()
    # COD routes to the buyer's order list; a mock-pay method would route to /checkout/pay.
    world.page.wait_for_url(re.compile(r".*/account/orders.*success=1.*"), timeout=timeouts.LONG)


@then("the order is placed and listed for the buyer")
def order_placed_and_listed(world: World) -> None:
    orders = world.service_factory.order.list_buyer_orders().get("orders") or []
    assert len(orders) == 1, f"the buyer should have exactly the one new order: {orders}"
    order_id = orders[0]["id"]
    order = world.service_factory.order.get_order(order_id).get("order", {})
    assert order.get("id") == order_id, f"GetOrder returned the wrong order: {order}"
    world.state.order_id = order_id
    world.state.extra["order_id"] = order_id

    assert order.get("status") == "ORDER_STATUS_PENDING", f"order status: {order}"
    lines = [i.get("listingId") for i in order.get("items") or []]
    assert lines == [_seeded_listing_id(world)], f"order items: {lines}"

    # The buyer's order list in the UI shows that same order.
    orders_page: OrdersListPage = world.get_page(PageName.ACCOUNT_ORDERS)  # type: ignore[assignment]
    expect(orders_page.order_cards.first).to_be_visible(timeout=timeouts.DEFAULT)
    detail = world.page.locator(f'a[href="/account/orders/{order_id}"]')
    expect(detail.first).to_be_visible(timeout=timeouts.DEFAULT)


@then("no purchase event is pushed to the GA4 dataLayer")
def no_browser_purchase(world: World) -> None:
    purchases = _data_layer_events(world, "purchase")
    assert purchases == [], f"the browser must not push purchase to GA4: {purchases}"


def _tracked_purchases(world: World) -> int:
    seller = _seller(world)
    analytics = AnalyticsService(token=seller.token)
    try:
        resp = analytics.funnel_response(seller.user_id)
    finally:
        analytics.close()
    assert resp.status_code == 200, f"GetSellerFunnel: {resp.status_code} {resp.text}"
    return int(resp.json().get("purchases", 0))


@then("the seller's conversion funnel counts one purchase")
def seller_funnel_counts_one_purchase(world: World) -> None:
    deadline = time.monotonic() + _FUNNEL_WAIT_SECONDS
    while (count := _tracked_purchases(world)) == 0 and time.monotonic() < deadline:
        time.sleep(2)
    assert count == 1, f"the new seller's funnel counts {count} purchases"
    time.sleep(_FUNNEL_SETTLE_SECONDS)
    count = _tracked_purchases(world)
    assert count == 1, f"the new seller's funnel counts {count} purchases"


# ============================================================================
# Shared seller, buyer, chat and notification helpers
# ============================================================================

_NOTIFICATION_POLL_SECONDS = 30


def _buyer(world: World):
    buyer = world.state.extra.get("seeded_buyer")
    assert buyer and buyer.token, "no seeded buyer; tag the scenario @needsBuyer"
    return buyer


def _seller(world: World):
    seller = world.state.seeded_seller
    assert seller and seller.token, "no seeded seller; tag the scenario @needsSeller"
    return seller


def _act_as(world: World, user) -> None:
    """Switch every gateway client to this account's token."""
    world.service_factory.set_token(user.token)
    world.state.current_user = user


def _order(world: World) -> dict:
    """GetOrder as the buyer (who owns it)."""
    _act_as(world, _buyer(world))
    resp = world.service_factory.order.get_order(world.state.order_id)
    order = resp.get("order", {})
    assert order.get("id") == world.state.order_id, f"GetOrder returned the wrong order: {resp}"
    return order


def _thread_messages(world: World, user) -> list[dict]:
    _act_as(world, user)
    return world.service_factory.chat.get_thread_messages(world.state.extra["chat_thread_id"])


@given("the buyer who placed the order is logged in")
def seeded_buyer_logged_in(world: World) -> None:
    # The order belongs to the @needsBuyer account, not to a shared test-data buyer.
    _act_as(world, _buyer(world))


@given("an order has been placed and is pending fulfillment")
def order_placed_pending_fulfillment_step(world: World) -> None:
    assert world.state.order_id, "the @needsOrder hook did not create an order"
    order = _order(world)
    assert order.get("status") == "ORDER_STATUS_PENDING", f"unexpected order status: {order}"
    assert order.get("buyerId") == _buyer(world).user_id, f"order is not the buyer's: {order}"
    assert order.get("sellerId") == _seller(world).user_id, f"order is not the seller's: {order}"


@when("the buyer sends a chat inquiry to the seller regarding the order")
def buyer_sends_chat_inquiry_to_seller(world: World) -> None:
    order = _order(world)
    listing_id = (order.get("items") or [{}])[0].get("listingId", "")
    text = f"Xin chào Shop, đơn hàng {world.state.order_id} của tôi dự kiến khi nào giao?"
    chat = world.service_factory.chat
    thread = chat.get_or_create_thread(order["sellerId"], listing_id)
    assert thread.get("id"), f"GetOrCreateThread returned no thread: {thread}"
    msg = chat.send_message(thread["id"], text)
    assert msg.get("id"), f"SendMessage returned no message: {msg}"
    world.state.extra["chat_thread_id"] = thread["id"]
    world.state.extra["chat_inquiry"] = text


@when("the seller replies to the buyer inquiry")
def seller_replies_to_buyer(world: World) -> None:
    reply = "Chào bạn, đơn hàng đã đóng gói xong và đang chờ bàn giao cho SPX Express hôm nay ạ!"
    _act_as(world, _seller(world))
    msg = world.service_factory.chat.send_message(world.state.extra["chat_thread_id"], reply)
    assert msg.get("id"), f"SendMessage returned no message: {msg}"
    world.state.extra["chat_reply"] = reply


@then("the buyer sees the seller's reply in the conversation thread")
def buyer_sees_seller_reply(world: World) -> None:
    reply = world.state.extra["chat_reply"]
    seller = _seller(world)
    messages = _thread_messages(world, _buyer(world))
    got = [m for m in messages if m.get("content") == reply]
    assert got, f"buyer's thread has no seller reply: {messages}"
    assert got[0].get("senderId") == seller.user_id, f"wrong sender: {got[0]}"
    ordered = [m.get("content") for m in messages]
    assert ordered.index(reply) > ordered.index(world.state.extra["chat_inquiry"]), ordered
    threads = {t["id"]: t for t in world.service_factory.chat.list_threads()}
    thread = threads.get(world.state.extra["chat_thread_id"], {})
    assert int(thread.get("unreadCountBuyer", 0)) >= 1, f"buyer sees no unread: {thread}"


def _find_notifications(world: World, user, kind: str, needle: str) -> list[dict]:
    """The `user`'s notifications of `kind` mentioning `needle` in title, body or link."""
    _act_as(world, user)
    return [
        n
        for n in world.service_factory.notification.list_notifications()
        if n.get("type") == kind
        and needle in f"{n.get('title', '')} {n.get('body', '')} {n.get('linkUrl', '')}"
    ]


def _poll_notification(world: World, user, kind: str, needle: str) -> list[dict]:
    """Bounded poll for a `kind` notification of `user` mentioning `needle`."""
    deadline = time.time() + _NOTIFICATION_POLL_SECONDS
    while True:
        found = _find_notifications(world, user, kind, needle)
        if found or time.time() >= deadline:
            return found
        time.sleep(2)


def _poll_buyer_notification(world: World, kind: str, needle: str) -> list[dict]:
    return _poll_notification(world, _buyer(world), kind, needle)
