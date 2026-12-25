import json
from pathlib import Path
from typing import Any

import pytest
import qdrant_client
from fakeredis import aioredis
from qdrant_client import models

from app.modules.business.recommendation.adapters.qdrant import QdrantCandidateSource
from app.modules.business.recommendation.schemas import RecommendationQuery
from tests.unit.recs_support import build_service

GOLDEN = json.loads(
    (
        Path(__file__).resolve().parents[5]
        / "recsys"
        / "tests"
        / "golden"
        / "published_generation.json"
    ).read_text()
)


async def _stores() -> tuple[QdrantCandidateSource, Any]:
    client = qdrant_client.AsyncQdrantClient(location=":memory:")
    for name, points in GOLDEN["qdrant"].items():
        await client.create_collection(
            collection_name=name,
            vectors_config=models.VectorParams(size=4, distance=models.Distance.COSINE),
        )
        await client.upsert(
            collection_name=name, points=[models.PointStruct(**p) for p in points]
        )
    redis = aioredis.FakeRedis(decode_responses=True)
    await redis.mset(GOLDEN["redis"])
    source = QdrantCandidateSource(
        client,
        collection="item_als_vectors",
        vector_dim=4,
        distance="Cosine",
        timeout_s=1.0,
    )
    return source, redis


async def test_published_payload_fixture_is_read_as_written():
    source, redis = await _stores()
    assert await source.ready("g1")
    stored = await source.similar("cart", top_k=10, generation="g1")
    assert [(c.listing_id, c.seller_id, c.category_id, c.visible) for c in stored] == [
        ("banned", "S2", "C1", False),
        ("published", "S3", "C1", True),
    ]

    result = await build_service(source, redis).recommend(
        RecommendationQuery(
            placement_id="cart_cross_sell", context_listing_ids=["cart"]
        )
    )

    assert [i.listing_id for i in result.items] == ["published"]
    assert (result.model_version, result.tier) == ("g1", "cart_cross_similarity")


@pytest.mark.parametrize("placement_id", ["cart_cross_sell", "home_feed"])
async def test_published_popular_list_never_serves_the_banned_listing(placement_id):
    source, redis = await _stores()

    result = await build_service(source, redis).recommend(
        RecommendationQuery(
            placement_id=placement_id, context_listing_ids=["not-published-yet"]
        )
    )

    assert [i.listing_id for i in result.items] == ["published"]
