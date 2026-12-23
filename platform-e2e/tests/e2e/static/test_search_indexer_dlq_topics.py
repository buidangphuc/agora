from __future__ import annotations

from pathlib import Path

ROOT = Path(__file__).resolve().parents[4]
TOPICS = ROOT / "platform-core/infra/topics.txt"
INDEXER_TOPICS = ["listing.events", "order.events", "engagement.events"]


def test_C17_redpanda_init_creates_search_indexer_dlq_topics():
    created = set(TOPICS.read_text().split())
    missing = [f"search-indexer.{t}.dlq" for t in INDEXER_TOPICS if f"search-indexer.{t}.dlq" not in created]
    assert not missing, f"redpanda-init must create {missing}"
