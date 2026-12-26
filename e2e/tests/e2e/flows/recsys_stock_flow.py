"""Whether a recommendation generation is serving, read from Qdrant.

QDRANT_URL    serving Qdrant (default http://localhost:6333)
"""

from __future__ import annotations

import os

import httpx

ITEM_ALIAS = "item_als_vectors"


def qdrant_url() -> str:
    return os.getenv("QDRANT_URL", "http://localhost:6333")


def has_serving_generation() -> bool:
    aliases = httpx.get(f"{qdrant_url()}/aliases", timeout=30.0)
    aliases.raise_for_status()
    target = next(
        (
            a["collection_name"]
            for a in aliases.json()["result"]["aliases"]
            if a["alias_name"] == ITEM_ALIAS
        ),
        None,
    )
    if target is None:
        return False
    return httpx.get(f"{qdrant_url()}/collections/{target}", timeout=30.0).status_code == 200
