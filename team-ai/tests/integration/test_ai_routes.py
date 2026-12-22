"""HTTP assistant routes: bearer principal, listing.write scope, seller binding."""

from dataclasses import replace

import pytest

from app.bootstrap.application import create_app
from app.bootstrap.state import get_app_resources
from app.core.redaction import RedactionPolicy
from app.modules.business.ai_assistant.adapters.listing import ListingFacts
from app.modules.business.ai_assistant.copilot import ChatCopilotService
from tests.factories import api_client_for, api_key_entry, build_test_settings

BASE = "/api/v1/ai"
SELLER_A = {"Authorization": "Bearer seller-a-token"}
ADMIN = {"Authorization": "Bearer admin-token"}
READER = {"Authorization": "Bearer reader-token"}
LISTING_ID = "listing-1"

ROUTES = [
    ("/assistant", {"message": "tai nghe bluetooth", "top_k": 2}),
    ("/magic-listing", {"title_hint": "áo thun nam"}),
    ("/chat-copilot", {"buyer_message": "còn hàng không?"}),
]
SELLER_ROUTES = ROUTES[1:]


class FakeListing:
    def __init__(self) -> None:
        self.calls: list[str] = []

    async def get(self, listing_id: str, *, timeout_s: float) -> ListingFacts | None:
        self.calls.append(listing_id)
        return ListingFacts(
            listing_id=listing_id,
            title="Tai nghe",
            price=350000,
            currency="VND",
            published=True,
            stock=3,
            seller_id="svc-b",
        )


def _app(**settings):
    return create_app(
        settings=build_test_settings(
            AUTH_API_KEYS=", ".join(
                (
                    api_key_entry("svc-a", "seller-a-token", "listing.write"),
                    api_key_entry("svc-b", "admin-token", "listing.write", "admin"),
                    api_key_entry("reader", "reader-token", "ai.classify"),
                )
            ),
            **settings,
        )
    )


def _use_listing(app) -> FakeListing:
    listing = FakeListing()
    resources = get_app_resources(app)
    copilot = ChatCopilotService(
        redaction=RedactionPolicy(mode="redacted"), listing=listing
    )
    resources.ai_assistant = replace(resources.ai_assistant, copilot=copilot)
    return listing


@pytest.mark.parametrize(("path", "body"), ROUTES)
async def test_assistant_routes_require_bearer_token(path, body):
    app = _app()
    async with api_client_for(app) as client:
        listing = _use_listing(app)
        response = await client.post(BASE + path, json=body)

    assert response.status_code == 401
    assert listing.calls == []


@pytest.mark.parametrize(("path", "body"), SELLER_ROUTES)
async def test_seller_tools_require_listing_write_scope(path, body):
    async with api_client_for(_app()) as client:
        response = await client.post(BASE + path, json=body, headers=READER)

    assert response.status_code == 403


async def test_assistant_route_needs_a_principal_only():
    async with api_client_for(_app()) as client:
        response = await client.post(
            BASE + "/assistant",
            json={"message": "tai nghe", "top_k": 2},
            headers=READER,
        )

    assert response.status_code == 200


async def test_copilot_other_seller_id_denied_before_lookup():
    app = _app()
    async with api_client_for(app) as client:
        listing = _use_listing(app)
        response = await client.post(
            BASE + "/chat-copilot",
            json={
                "buyer_message": "còn hàng không?",
                "seller_id": "svc-b",
                "listing_id": LISTING_ID,
            },
            headers=SELLER_A,
        )

    assert response.status_code == 403
    assert listing.calls == []


async def test_copilot_admin_may_use_other_seller_id():
    app = _app()
    async with api_client_for(app) as client:
        listing = _use_listing(app)
        response = await client.post(
            BASE + "/chat-copilot",
            json={
                "buyer_message": "còn hàng không?",
                "seller_id": "svc-b",
                "listing_id": LISTING_ID,
            },
            headers={"Authorization": "Bearer admin-token"},
        )

    assert response.status_code == 200
    assert listing.calls == [LISTING_ID]
    assert response.json()["quick_replies"]


async def test_copilot_own_seller_id_is_accepted():
    app = _app()
    async with api_client_for(app) as client:
        _use_listing(app)
        response = await client.post(
            BASE + "/chat-copilot",
            json={"buyer_message": "còn hàng không?", "seller_id": "svc-a"},
            headers=SELLER_A,
        )

    assert response.status_code == 200


async def test_assistant_returns_no_cards_when_grounding_unavailable():
    async with api_client_for(_app()) as client:
        response = await client.post(
            BASE + "/assistant",
            json={"message": "tai nghe bluetooth", "top_k": 2},
            headers=SELLER_A,
        )

    assert response.status_code == 200
    body = response.json()
    assert body["product_cards"] == []
    assert body["reply_text"]
    assert body["suggested_followups"]


async def test_magic_listing_returns_generated_fields():
    async with api_client_for(_app()) as client:
        response = await client.post(
            BASE + "/magic-listing",
            json={"title_hint": "áo thun nam"},
            headers=SELLER_A,
        )

    assert response.status_code == 200
    assert response.json()["generated_title"]


async def test_chat_copilot_returns_quick_replies():
    async with api_client_for(_app()) as client:
        response = await client.post(
            BASE + "/chat-copilot",
            json={"buyer_message": "còn hàng không?"},
            headers=SELLER_A,
        )

    assert response.status_code == 200
    assert response.json()["quick_replies"]


async def test_assistant_rejects_top_k_zero():
    async with api_client_for(_app()) as client:
        response = await client.post(
            BASE + "/assistant", json={"message": "x", "top_k": 0}, headers=SELLER_A
        )

    assert response.status_code == 422


async def test_magic_listing_rejects_short_title():
    async with api_client_for(_app()) as client:
        response = await client.post(
            BASE + "/magic-listing", json={"title_hint": "a"}, headers=SELLER_A
        )

    assert response.status_code == 422


async def test_assistant_route_is_rate_limited_per_principal():
    async with api_client_for(_app(RATE_LIMIT_PRINCIPAL_PER_MINUTE=2)) as client:
        body = {"message": "tai nghe", "top_k": 2}
        for _ in range(2):
            allowed = await client.post(
                BASE + "/assistant", json=body, headers=SELLER_A
            )
            assert allowed.status_code == 200
        limited = await client.post(BASE + "/assistant", json=body, headers=SELLER_A)

    assert limited.status_code == 429
    assert limited.headers.get("retry-after")
