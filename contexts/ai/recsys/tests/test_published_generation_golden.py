from __future__ import annotations

import json
from datetime import datetime
from pathlib import Path

import pandas as pd

from recsys.config import Settings
from recsys.publish import publish_generation
from tests.fakes import FakeQdrantClient, FakeRedis

GOLDEN = Path(__file__).parent / "golden" / "published_generation.json"
UPDATED_AT = "2026-11-06T12:00:00+00:00"
VECTORS = {
    "cart": [1.0, 0.0, 0.0, 0.0],
    "banned": [0.96, 0.28, 0.0, 0.0],
    "published": [0.8, 0.6, 0.0, 0.0],
}


def published(tmp_path) -> dict:
    attributes = tmp_path / "attributes"
    attributes.mkdir()
    pd.DataFrame(
        [
            ["cart", "S1", "C1", 100, "LISTING_STATUS_PUBLISHED"],
            ["banned", "S2", "C1", 200, "LISTING_STATUS_BANNED"],
            ["published", "S3", "C1", 300, "LISTING_STATUS_PUBLISHED"],
        ],
        columns=["listing_id", "seller_id", "category_id", "price", "status"],
    ).to_parquet(attributes / "as_of=20261106T000000Z.parquet", index=False)
    settings = Settings(
        als_rank=4, top_n=10, redis_host="redis.invalid", item_attributes_v2_dir=str(attributes)
    )
    redis, qdrant = FakeRedis(), FakeQdrantClient()
    publish_generation(
        settings,
        "g1",
        {"u1": [("banned", 0.9), ("published", 0.8)]},
        {"cart": [("banned", 0.96), ("published", 0.8)]},
        [("banned", 9.0), ("published", 5.0)],
        list(VECTORS.items()),
        [("u1", VECTORS["cart"])],
        redis_client=redis,
        qdrant_client=qdrant,
    )
    collections = {}
    for name, points in qdrant.collections.items():
        collections[name] = []
        for point_id, point in points.items():
            assert datetime.fromisoformat(point["payload"]["updated_at"]).tzinfo is not None
            payload = {**point["payload"], "updated_at": UPDATED_AT}
            collections[name].append({"id": point_id, "vector": point["vector"], "payload": payload})
    return {"qdrant": collections, "redis": redis.store}


def test_the_published_generation_equals_the_golden_that_ai_reads(tmp_path):
    assert published(tmp_path) == json.loads(GOLDEN.read_text())
