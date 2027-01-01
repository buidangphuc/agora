from __future__ import annotations

import time
from collections.abc import Callable

from playwright.sync_api import Locator, Page, expect

from config.settings import get_settings
from src.constants import timeouts
from src.core.base_page import goto_streamed
from tests.e2e.flows.auth_flow import admin_url, session_cookies
from tests.e2e.support import dde_support as d
from tests.e2e.support import order_lifecycle_support as ol
from tests.e2e.support import order_work_support as feed
from tests.e2e.support import parcel_support
from tests.e2e.support import plp_support as p
from tests.e2e.support import prm_rma_support as r
from tests.e2e.support.oic_order_support import ORDER, PAYMENT, Actor, OicWorld, ok, post
from tests.e2e.support.world import World

COD = "PAYMENT_METHOD_COD"
CASH_AMOUNT = 100_000
IN_DISPUTE = "UNDO_STAGE_IN_DISPUTE"
SELLER_OWES_RULED = "UNDO_STAGE_SELLER_OWES_RULED"
UNDO_DONE = "UNDO_STAGE_UNDO_DONE"
RETURN_REJECTED = "UNDO_STAGE_RETURN_REJECTED"
DISPUTE_ACTION = "UNDO_ACTION_DISPUTE"
WAIT_S = 90.0


def money(amount: int) -> str:
    return f"{amount:,}".replace(",", ".") + "đ"


def until(read: Callable[[], object], what: str, timeout: float = WAIT_S) -> None:
    deadline = time.monotonic() + timeout
    got = read()
    while not got and time.monotonic() < deadline:
        time.sleep(1)
        got = read()
    assert got, f"{what} not seen after {timeout:.0f}s"


def undo_of(w: OicWorld, actor: Actor) -> dict:
    body = {"orderId": w.orders["order"]}
    undos = ok(post(w, actor, ORDER, "ListOrderUndos", body)).get("undos", [])
    mine = [u for u in undos if u.get("returnId") == w.data["return_id"]]
    assert len(mine) == 1, undos
    return mine[0]


def wait_stage(w: OicWorld, actor: Actor, stage: str) -> dict:
    until(lambda: undo_of(w, actor).get("stage") == stage, f"stage {stage}")
    return undo_of(w, actor)


def held_for_rulings(w: OicWorld) -> int:
    resp = post(w, w.actors["seller"], PAYMENT, "GetWalletBalance", {})
    return int(ok(resp).get("heldForRulings", 0))


def notice_once(w: OicWorld, who: str, code: str) -> None:
    want = {"code": f"NOTIFICATION_CODE_{code}", "order_id": w.orders["order"]}
    actor = w.actors[who]
    assert feed.wait_count(w, actor, **want), feed.feed(w, actor)
    found = feed.settle(w, actor, **want)
    assert len(found) == 1, found


def no_notice(w: OicWorld, who: str, code: str) -> None:
    found = feed.matching(
        w, w.actors[who], code=f"NOTIFICATION_CODE_{code}", order_id=w.orders["order"]
    )
    assert found == [], found


def credited_sale(w: OicWorld) -> None:
    seller = p.seller_with_listing(w, 500_000, "L")
    buyer = p.buyer(w, "buyer")
    order_id, _ = p.place_and_pay(w, buyer, "L")
    p.ship_and_complete(w, seller, buyer, order_id)
    until(lambda: p.balance(w, seller) > 0, "a credited sale")


def reported_cash_return(w: OicWorld) -> None:
    if "seller" not in w.actors:
        p.seller_with_listing(w, 500_000, "L")
    seller, buyer = w.actors["seller"], p.buyer(w, "buyer")
    order_id = ol.place(w, buyer, "L", 1, COD)
    ol.ship(w, order_id, seller)
    return_id = r.new_return(w, buyer, order_id, CASH_AMOUNT)["id"]
    r.approve(w, seller, return_id)
    ok(r.decide_return(w, seller, return_id, r.REFUND_NOW))
    ok(r.report_cash_paid(w, seller, return_id))
    w.orders["order"] = order_id
    w.data["return_id"] = return_id


def open_dispute(w: OicWorld) -> None:
    resp = d.create_dispute(w, w.actors["buyer"], w.orders["order"], w.data["return_id"])
    w.data["dispute_id"] = ok(resp)["dispute"]["id"]


def rule(w: OicWorld, ruling: str) -> None:
    staff = d.admin(w)
    ok(d.resolve(w, staff, w.data["dispute_id"], d.INVESTIGATING))
    ok(d.resolve(w, staff, w.data["dispute_id"], d.RESOLVED, f"DISPUTE_RULING_{ruling}"))


def completed_order_in_dispute(w: OicWorld) -> None:
    seller = p.seller_with_listing(w, 500_000, "L")
    buyer = p.buyer(w, "buyer")
    order_id = ol.place(w, buyer, "L", 1, COD)
    ol.ship(w, order_id, seller)
    return_id = r.new_return(w, buyer, order_id, CASH_AMOUNT)["id"]
    ok(r.decide_return(w, seller, return_id, r.REJECT))
    parcel_support.receive((order_id, buyer.token))
    w.orders["order"] = order_id
    w.data["return_id"] = return_id
    open_dispute(w)
    wait_stage(w, buyer, IN_DISPUTE)


def sign_in(world: World, actor: Actor) -> None:
    world.context.clear_cookies()
    world.context.add_cookies(session_cookies(world.settings, actor.token))


def open_card(world: World, w: OicWorld, who: str) -> Locator:
    settings = get_settings()
    seller = who == "seller"
    sign_in(world, w.actors[who])
    base = settings.seller_base_url if seller else settings.base_url
    path = "/seller/orders/" if seller else "/account/orders/"
    goto_streamed(world.page, f"{base.rstrip('/')}{path}{w.orders['order']}?tab=returns")
    card = world.page.get_by_test_id("seller-return" if seller else "undo-card")
    card = card.filter(visible=True)
    expect(card).to_have_count(1, timeout=timeouts.NAVIGATION)
    return card


def wait_card_text(world: World, card: Locator, text: str) -> None:
    def seen() -> bool:
        if text in card.inner_text():
            return True
        world.page.reload(wait_until="domcontentloaded")
        card.wait_for(timeout=timeouts.NAVIGATION)
        return False

    until(seen, f"{text!r} on the card")


def queue_link(world: World, page: Page, dispute_id: str) -> Locator:
    link = page.locator(f'a[href="/admin/disputes?dispute={dispute_id}"]')

    def seen() -> bool:
        goto_streamed(page, admin_url(world, "/admin/undos?queue=in_dispute"))
        while True:
            table = page.get_by_role("table")
            expect(table.or_(page.get_by_text("Không có việc nào đang chờ."))).to_be_visible(
                timeout=timeouts.NAVIGATION
            )
            if link.count():
                return True
            following = page.get_by_role("link", name="Trang sau")
            if not following.count():
                return False
            goto_streamed(page, admin_url(world, following.get_attribute("href")))

    until(seen, f"dispute {dispute_id} in the queue")
    return link
