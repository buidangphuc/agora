"""Runs INSIDE the recsys job image (mounted at /work by recsys_job.py).

Forgets every generation and the Redis registry of the stack's LIVE serving data (Redis DB 0, the
default Qdrant collections and aliases) with `_reset_live` of tests/e2e/flows/recsys_job_driver.py,
which the host side copies to /work/driver.py. /work/plan.json carries the keys that driver.py reads
when it is imported. Only the image's own dependencies are used (redis, qdrant).
"""

from __future__ import annotations

import os
import sys

sys.path.insert(0, "/work")
import driver  # noqa: E402
from qdrant_client import QdrantClient  # noqa: E402
from redis import Redis  # noqa: E402

if __name__ == "__main__":
    driver._reset_live(
        Redis(host=os.environ.get("REDIS_HOST", "redis"), port=6379, db=0, decode_responses=True),
        QdrantClient(url=os.environ.get("QDRANT_URL", "http://qdrant:6333")),
    )
