"""The featurestore definitions the scenarios read and fake, one version per name.

Copied next to `driver.py` into /work by the job flows and imported there by the drivers, so it uses the
standard library only. `unit/test_feature_views.py` compares it with the registry.
"""

from __future__ import annotations

VERSIONS = {
    "als_interactions": 4,
    "rank_training": 2,
    "item_popularity": 3,
    "user_activity": 3,
    "user_preferences": 2,
}
DATASETS = ("als_interactions", "rank_training")


def label(name: str) -> str:
    return f"{name}@v{VERSIONS[name]}"


def directory(name: str) -> str:
    """Where the job writes the snapshots of `name`, relative to its offline dir."""
    return f"{'datasets/' if name in DATASETS else ''}{name}/v{VERSIONS[name]}"


def online_key(name: str, entity: str) -> str:
    return f"fs:{name}:v{VERSIONS[name]}:{entity}"
