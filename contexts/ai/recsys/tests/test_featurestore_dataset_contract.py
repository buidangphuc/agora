from __future__ import annotations

import hashlib
import json
from pathlib import Path

from recsys.config import Settings
from recsys.dataset import resolve_dataset, resolve_rank_dataset
from recsys.interactions import dataset_triples
from recsys.pipeline import run, timestamped_interactions
from recsys.ranker.training import read_dataset
from recsys.spark import build_spark
from tests.fakes import FakeQdrantClient, FakeRedis
from tests.pipeline_fixture import ALS, outcome, settings, versions

GOLDEN = Path(__file__).resolve().parents[2] / "featurestore/tests/golden/datasets/als_interactions/v4"
RANK_GOLDEN = GOLDEN.parents[1] / "rank_training/v2"


def test_resolves_the_featurestore_golden():
    dataset = resolve_dataset(Settings(dataset_dir=str(GOLDEN)))

    (manifest_file,) = GOLDEN.glob("*.manifest.json")
    manifest = json.loads(manifest_file.read_text())
    assert dataset.lineage == {
        "name": "als_interactions",
        "version": 4,
        "as_of": "2026-10-09T12:00:00Z",
        "sha256": manifest["file_sha256"],
    }
    assert hashlib.sha256(Path(dataset.path).read_bytes()).hexdigest() == manifest["file_sha256"]


def test_the_training_reads_every_row_of_the_featurestore_golden():
    cfg = Settings(dataset_dir=str(GOLDEN), spark_master="local[1]")
    spark = build_spark(cfg)
    try:
        events = spark.read.parquet(resolve_dataset(cfg).path)
        triples = {(r["user_key"], r["listing_id"]): r["weight"] for r in dataset_triples(events).collect()}
        times = {
            (r["user_id"], r["listing_id"]): r["timestamp"]
            for r in timestamped_interactions(events).collect()
        }
    finally:
        spark.stop()

    assert triples == {("u1", "L1"): 5.0, ("u1", "L2"): 5.0, ("u2", "L1"): 10.0}
    latest = max(times.values())
    assert {pair: latest - at for pair, at in times.items()} == {
        ("u1", "L1"): 0.0,
        ("u1", "L2"): 3600.0,
        ("u2", "L1"): 7200.0,
    }


def test_the_registered_model_names_the_featurestore_golden(reg):
    cfg = settings(GOLDEN, "g1", reg, gate_max_list_overlap=1.0)

    summary = run(cfg, redis_client=FakeRedis(), qdrant_client=FakeQdrantClient())

    (manifest_file,) = GOLDEN.glob("*.manifest.json")
    manifest = json.loads(manifest_file.read_text())
    (version,) = versions(reg, ALS)
    tags = reg.tags(ALS, version)
    assert outcome(reg, ALS, version) == summary["decision"] == "promoted", summary
    assert tags["lineage.model_version"] == summary["model_version"] == "g1"
    assert {key: tags.get(f"lineage.{key}") for key in ("dataset", "dataset_as_of", "dataset_sha256")} == {
        "dataset": "als_interactions@v4",
        "dataset_as_of": manifest["as_of"],
        "dataset_sha256": manifest["file_sha256"],
    }


def test_the_ranker_reads_every_row_of_the_featurestore_ranking_golden():
    frame = read_dataset(resolve_rank_dataset(Settings(rank_dataset_dir=str(RANK_GOLDEN))).path)

    assert frame[["user_key", "impression_id", "listing_id", "position", "label"]].values.tolist() == [
        ["u1", "I1", "L1", 1, 1],
        ["u1", "I1", "L2", 2, 2],
        ["u1", "I1", "L3", 3, 0],
    ]
