from collections.abc import Sequence
from dataclasses import dataclass

import grpc

from app.core.request_context import get_request_id
from app.modules.business.ai_assistant.adapters.errors import RetrievalError
from app.modules.platform.identity.schemas import PrincipalType
from app.transport.grpc._pb.platform.listing.v1 import listing_pb2, listing_pb2_grpc


@dataclass(frozen=True, slots=True)
class ListingFacts:
    listing_id: str
    title: str
    price: int
    currency: str
    published: bool
    stock: int = 0
    seller_id: str = ""


class GrpcListingReader:
    def __init__(
        self,
        channel: grpc.aio.Channel,
        *,
        principal_id: str,
        principal_scopes: Sequence[str],
    ) -> None:
        self._channel = channel
        self._metadata = (
            ("x-principal-id", principal_id),
            ("x-principal-type", PrincipalType.SERVICE),
            ("x-principal-scopes", ",".join(principal_scopes)),
        )

    async def get(self, listing_id: str, *, timeout_s: float) -> ListingFacts | None:
        try:
            reply = await listing_pb2_grpc.ListingServiceStub(self._channel).GetListing(
                listing_pb2.GetListingRequest(id=listing_id),
                timeout=timeout_s,
                metadata=(*self._metadata, ("x-request-id", get_request_id())),
            )
        except grpc.aio.AioRpcError as exc:
            if exc.code() == grpc.StatusCode.NOT_FOUND:
                return None
            raise _failure(exc) from exc
        return _facts(reply.listing)

    async def get_many(
        self, listing_ids: list[str], *, timeout_s: float
    ) -> list[ListingFacts]:
        if not listing_ids:
            return []
        try:
            reply = await listing_pb2_grpc.ListingServiceStub(
                self._channel
            ).BatchGetListings(
                listing_pb2.BatchGetListingsRequest(ids=listing_ids),
                timeout=timeout_s,
                metadata=(*self._metadata, ("x-request-id", get_request_id())),
            )
        except grpc.aio.AioRpcError as exc:
            raise _failure(exc) from exc
        return [_facts(listing) for listing in reply.listings]


def _failure(exc: grpc.aio.AioRpcError) -> Exception:
    if exc.code() == grpc.StatusCode.DEADLINE_EXCEEDED:
        return TimeoutError("listing lookup deadline exceeded")
    return RetrievalError(f"listing lookup rejected: {exc.code().name}")


def _facts(listing: listing_pb2.Listing) -> ListingFacts:
    return ListingFacts(
        listing_id=listing.id,
        title=listing.title,
        price=listing.price,
        currency=listing.currency,
        published=listing.status == listing_pb2.LISTING_STATUS_PUBLISHED,
        stock=(
            sum(v.stock for v in listing.variants)
            if listing.variants
            else listing.stock
        ),
        seller_id=listing.seller_id,
    )
