from __future__ import annotations

from collections.abc import AsyncIterator
from contextlib import asynccontextmanager
from typing import Any, cast

import grpc
import pytest
from fakeredis import aioredis
from loguru import logger

from app.modules.business.recommendation.schemas import (
    RecommendationQuery,
    RecommendationResult,
    RecommendedItem,
)
from app.modules.business.recommendation.service import RecommendationService
from app.transport.grpc._pb.platform.recommendation.v1 import (
    recommendation_pb2 as pb,
    recommendation_pb2_grpc,
)
from app.transport.grpc.server import build_grpc_server
from app.transport.grpc.servicers.recommendation import (
    recommendation_service_registration,
)
from tests.factories import allow_all_limiter
from tests.unit.recs_support import (
    FakeStock,
    Source,
    build_service,
    cand,
    popular_entry,
    seed_popular,
    write_placements,
)

_MD = (
    ("x-principal-id", "u1"),
    ("x-principal-type", "user"),
    ("x-principal-scopes", "listing.read"),
)


class _Fake:
    def __init__(self) -> None:
        self.queries: list[RecommendationQuery] = []

    async def recommend(self, query: RecommendationQuery) -> RecommendationResult:
        self.queries.append(query)
        return RecommendationResult(
            items=[RecommendedItem(listing_id="l1", score=0.9, rank=1)],
            model_version="als-1",
            placement_id="cart_cross_sell",
            tier="seed_vector_similarity",
            ranker="similarity",
            arm="none",
        )


@asynccontextmanager
async def _serving(
    service: Any,
) -> AsyncIterator[recommendation_pb2_grpc.RecommendationServiceStub]:
    server = build_grpc_server(
        registrations=(
            recommendation_service_registration(cast("RecommendationService", service)),
        ),
        rate_limiter=allow_all_limiter(),
    )
    port = server.add_insecure_port("127.0.0.1:0")
    await server.start()
    try:
        async with grpc.aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            yield recommendation_pb2_grpc.RecommendationServiceStub(channel)
    finally:
        await server.stop(None)


def _ids(n: int) -> list[str]:
    return [f"ctx-listing-{i:03d}" for i in range(n)]


async def test_context_listing_ids_are_mapped_onto_the_query():
    service = _Fake()
    async with _serving(service) as stub:
        await stub.Recommend(
            pb.RecommendRequest(
                context=pb.RECOMMENDATION_CONTEXT_CART,
                context_listing_ids=["a", "b"],
            ),
            metadata=_MD,
        )
    assert service.queries[0].placement_id == "cart_cross_sell"
    assert list(service.queries[0].context_listing_ids) == ["a", "b"]


async def test_exactly_50_context_ids_are_served():
    service = _Fake()
    async with _serving(service) as stub:
        reply = await stub.Recommend(
            pb.RecommendRequest(context_listing_ids=_ids(50)), metadata=_MD
        )
    assert [i.listing_id for i in reply.items] == ["l1"]
    assert len(service.queries[0].context_listing_ids) == 50


async def test_context_over_the_limit_is_rejected():
    service = _Fake()
    async with _serving(service) as stub:
        with pytest.raises(grpc.aio.AioRpcError) as exc:
            await stub.Recommend(
                pb.RecommendRequest(context_listing_ids=_ids(51)), metadata=_MD
            )
    assert exc.value.code() == grpc.StatusCode.INVALID_ARGUMENT
    assert service.queries == []


async def test_no_context_ids_maps_to_an_empty_context():
    service = _Fake()
    async with _serving(service) as stub:
        await stub.Recommend(pb.RecommendRequest(), metadata=_MD)
    assert list(service.queries[0].context_listing_ids) == []


async def test_logs_carry_context_count_and_no_ids():
    service = _Fake()
    ids = _ids(3)
    lines: list[str] = []
    sink = logger.add(
        lambda m: lines.append(str(m)),
        format="{message} | {extra}",
        level="DEBUG",
    )
    try:
        async with _serving(service) as stub:
            await stub.Recommend(
                pb.RecommendRequest(
                    context=pb.RECOMMENDATION_CONTEXT_CART, context_listing_ids=ids
                ),
                metadata=_MD,
            )
    finally:
        logger.remove(sink)
    text = "\n".join(lines)
    assert "context_count=3" in text or "'context_count': 3" in text
    for listing_id in ids:
        assert listing_id not in text


class _TimedOutSource(Source):
    async def similar(self, seed_listing_id, *, top_k, generation):
        return []


async def test_retrieval_timeout_yields_popular_fallback(tmp_path):
    redis = aioredis.FakeRedis(decode_responses=True)
    await seed_popular(redis, [popular_entry("p1", 0.9), popular_entry("p2", 0.8)])
    placements = write_placements(
        tmp_path,
        "  home_feed:\n    candidate_ladder:\n      - strategy: seed_vector_similarity\n",
    )
    stock = FakeStock()
    service = build_service(_TimedOutSource(), redis, placements, stock_lookup=stock)
    async with _serving(service) as stub:
        reply = await stub.Recommend(
            pb.RecommendRequest(user_id="u1", seed_listing_id="seed"), metadata=_MD
        )
    assert [i.listing_id for i in reply.items] == ["p1", "p2"]
    assert stock.calls == []


async def test_the_served_model_version_names_generation_tier_ranker_and_arm_a_buyer_with_precomputed_recommendations_reports_the_user_tier():
    redis = aioredis.FakeRedis(decode_responses=True)
    await redis.set("recs:v1:serving", "g1")
    await redis.set(
        "recs:v1:gen:g1:user:u1",
        '[{"listing_id": "a", "score": 0.9, "visible": true}]',
    )
    service = build_service(Source(), redis)
    async with _serving(service) as stub:
        reply = await stub.Recommend(
            pb.RecommendRequest(context=pb.RECOMMENDATION_CONTEXT_HOMEPAGE),
            metadata=_MD,
        )
    assert [i.listing_id for i in reply.items] == ["a"]
    assert reply.model_version == "g1/user_precomputed/fixed_weights/none"


async def test_a_similar_items_request_reports_the_seed_tier_and_similarity_ranker():
    redis = aioredis.FakeRedis(decode_responses=True)
    await redis.set("recs:v1:serving", "g1")
    source = Source({"seed": [cand("n1", 0.9), cand("n2", 0.8)]})
    service = build_service(source, redis)
    async with _serving(service) as stub:
        reply = await stub.Recommend(
            pb.RecommendRequest(
                context=pb.RECOMMENDATION_CONTEXT_SIMILAR_ITEMS,
                seed_listing_id="seed",
            ),
            metadata=_MD,
        )
    assert [i.listing_id for i in reply.items] == ["n1", "n2"]
    assert reply.model_version == "g1/seed_vector_similarity/similarity/none"


async def test_redis_down_answers_ok_with_the_serving_fallback_version():
    redis = aioredis.FakeRedis(decode_responses=True, connected=False)
    service = build_service(Source({"seed": [cand("n1", 0.9)]}), redis)
    async with _serving(service) as stub:
        call = stub.Recommend(
            pb.RecommendRequest(context=pb.RECOMMENDATION_CONTEXT_HOMEPAGE),
            metadata=_MD,
        )
        reply = await call
        code = await call.code()

    assert code == grpc.StatusCode.OK
    assert list(reply.items) == []
    assert reply.model_version.startswith("serving-fallback/serving-fallback/")
