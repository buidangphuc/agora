"""Unit test (no stack): the definitions the scenarios use are the ones the registry holds."""

from pathlib import Path

import yaml

from tests.e2e.flows import feature_views

REGISTRY = Path(__file__).resolve().parents[2] / "contexts/ai/featurestore/registry/features.yaml"


def test_the_versions_are_the_registered_ones():
    registry = yaml.safe_load(REGISTRY.read_text())
    entries = [*registry["views"], *registry["datasets"]]
    registered = {e["name"]: e["version"] for e in entries if e["name"] != "item_attributes"}
    assert registered == feature_views.VERSIONS
    assert {d["name"] for d in registry["datasets"]} == set(feature_views.DATASETS)
