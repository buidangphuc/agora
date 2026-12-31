import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "asdlc"))
import units  # noqa: E402

REAL = units.load(ROOT)


def selected(path: str) -> set[str]:
    assert (ROOT / path).is_file(), path
    return {u.final_id for u in REAL.affected([path])}


@pytest.mark.parametrize(("golden", "provider", "consumers"), [
    ("{recsys}/tests/golden/published_generation.json", "recsys", ["ai"]),
    ("{modelserve}/tests/golden/embed_384.json", "modelserve", ["search"]),
    ("{featurestore}/tests/golden/datasets/als_interactions/v4/as_of=20261009T120000Z.parquet", "featurestore", ["recsys"]),
    ("{featurestore}/tests/golden/datasets/als_interactions/v4/as_of=20261009T120000Z.manifest.json", "featurestore", ["recsys"]),
    ("{analytics}/internal/export/testdata/export_schemas.json", "analytics", ["eval", "featurestore", "forecast"]),
    ("{analytics}/internal/export/testdata/assistant_cards.parquet", "analytics", ["eval", "featurestore", "forecast"]),
    ("{forecast}/tests/golden/listing_forecast.json", "forecast", ["analytics"]),
])
def test_a_golden_selects_its_provider_and_its_consumer(golden, provider, consumers):
    assert selected(REAL.expand(golden)) == {provider, *consumers}


def test_the_store_images_select_the_units_whose_tests_read_them():
    assert {"ai", "recsys", "langfuse-setup"} <= selected(REAL.expand("{compose}/infra.yaml"))


def test_the_stack_file_selects_verification_whose_test_reads_the_bucket_job():
    assert "verification" in selected(REAL.expand("{compose}/services.yaml"))


@pytest.mark.parametrize("path", ["{compose}/services.yaml", "{gitops}/platform/recsys/cronjob.yaml"])
def test_the_files_scanned_for_the_serving_half_select_finetune(path):
    assert "finetune" in selected(REAL.expand(path))


@pytest.mark.parametrize("path", [
    "{compose}/services.yaml", "{compose}/topics.txt", "{analytics}/internal/config/config.go",
])
def test_the_files_scanned_for_the_erasure_topics_select_recsys(path):
    assert "recsys" in selected(REAL.expand(path))


@pytest.mark.parametrize("name", ["assistant-features.json", "judge-criteria.json"])
def test_a_shared_list_selects_langfuse_setup_whose_test_reads_it(name):
    assert "langfuse-setup" in selected(REAL.expand(f"{{contracts}}/testdata/{name}"))
