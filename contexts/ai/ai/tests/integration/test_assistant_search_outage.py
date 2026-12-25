import asyncio
import shutil
import tempfile
from collections.abc import Iterator
from pathlib import Path

import grpc
import pytest

from app.bootstrap.application import create_app
from app.modules.business.ai_assistant.shopping import SEARCH_UNAVAILABLE_REPLY
from app.transport.grpc._pb.platform.ai.v1 import ai_pb2, ai_pb2_grpc
from app.transport.grpc._pb.platform.listing.v1 import listing_pb2, listing_pb2_grpc
from app.transport.grpc._pb.platform.search.v1 import search_pb2, search_pb2_grpc
from tests.factories import api_client_for, build_test_settings

RECOVERY_SECONDS = 20


class _Search(search_pb2_grpc.SearchServiceServicer):
    async def SearchListings(self, request, context):
        return search_pb2.SearchListingsResponse(
            hits=[search_pb2.SearchHit(listing_id="l-1")], model_version="hybrid@v1"
        )


class _Listing(listing_pb2_grpc.ListingServiceServicer):
    async def GetListing(self, request, context):
        return listing_pb2.GetListingResponse(
            listing=listing_pb2.Listing(
                id=request.id,
                title="Tai nghe Model 1",
                price=350000,
                currency="VND",
                status=listing_pb2.LISTING_STATUS_PUBLISHED,
            )
        )


async def _serve(address: str) -> grpc.aio.Server:
    server = grpc.aio.server()
    search_pb2_grpc.add_SearchServiceServicer_to_server(_Search(), server)
    listing_pb2_grpc.add_ListingServiceServicer_to_server(_Listing(), server)
    server.add_insecure_port(address)
    await server.start()
    return server


@pytest.fixture
def sockets() -> Iterator[Path]:
    path = Path(tempfile.mkdtemp(prefix="ai-", dir="/tmp"))
    yield path
    shutil.rmtree(path)


async def test_the_assistant_answers_normally_again_after_a_search_outage(
    sockets: Path,
):
    search_address = f"unix:{sockets}/search"
    listing_address = f"unix:{sockets}/listing"
    app = create_app(
        settings=build_test_settings(
            GRPC_HOST="127.0.0.1",
            RECS_SEARCH_ADDR=search_address,
            ASSISTANT_LISTING_ADDR=listing_address,
            ASSISTANT_SEARCH_TIMEOUT_SECONDS=5,
            ASSISTANT_LISTING_TIMEOUT_SECONDS=5,
        )
    )
    listing = await _serve(listing_address)
    search = await _serve(search_address)

    try:
        async with api_client_for(app):
            address = f"127.0.0.1:{app.state.grpc_port}"
            async with grpc.aio.insecure_channel(address) as channel:
                stub = ai_pb2_grpc.AIServiceStub(channel)

                async def ask() -> tuple[str, str, list[str]]:
                    reply = await stub.ShoppingAssistant(
                        ai_pb2.ShoppingAssistantRequest(message="tai nghe"),
                        metadata=(
                            ("x-principal-id", "u1"),
                            ("x-principal-type", "user"),
                            ("x-principal-scopes", "ai:use"),
                        ),
                        timeout=15,
                    )
                    cards = [card.listing_id for card in reply.product_cards]
                    return reply.reply_text, reply.model_version, cards

                before = await ask()
                assert before[1:] == ("mock:assistant-v1|hybrid@v1", ["l-1"])

                await search.stop(None)
                outage = (SEARCH_UNAVAILABLE_REPLY, "mock:assistant-v1", [])
                assert [await ask() for _ in range(3)] == [outage] * 3

                search = await _serve(search_address)
                async with asyncio.timeout(RECOVERY_SECONDS):
                    while (after := await ask()) == outage:
                        await asyncio.sleep(0.5)
                assert after == before
                assert await ask() == before
    finally:
        await search.stop(None)
        await listing.stop(None)
