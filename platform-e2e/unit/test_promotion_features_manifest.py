"""Unit tests (no stack): contexts/growth/promotion/FEATURES.yaml after promotion-go-sdk-v1 task 2.1."""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path

import jsonschema
import pytest
import yaml

ROOT = Path(__file__).resolve().parents[2]
MANIFEST = ROOT / "contexts/growth/promotion" / "FEATURES.yaml"
SCHEMA = ROOT / "platform-e2e" / "schemas" / "features.schema.json"
sys.path.insert(0, str(ROOT / "scripts"))
import units  # noqa: E402

PLACES = {u.id: u.path for u in units.load(ROOT).of_kind("go")}
OLD_PACKAGE = re.compile(r"internal/(service|handler|repository)\b")
CITATION = re.compile(
    rf"(?:\b(?P<unit>{'|'.join((*PLACES.values(), *PLACES))})`?[ /]`?)?"
    r"(?P<path>internal/[\w/]+(?:\.go)?)|\b(?P<test>Test[A-Z]\w*)"
)


@pytest.fixture(scope="module")
def doc() -> dict:
    return yaml.safe_load(MANIFEST.read_text())


@pytest.fixture(scope="module")
def by_id(doc: dict) -> dict:
    return {f["id"]: f for f in doc["features"]}


def test_manifest_validates_against_schema_scenario_concurrent_reserves_are_capped(doc):
    jsonschema.validate(doc, json.loads(SCHEMA.read_text()))


def test_runtime_hardening_entry_scenario_concurrent_reserves_are_capped(by_id):
    f = by_id["promotion.service-runtime-hardening"]
    assert f["persona"] == "admin"
    assert f["priority"] == "P1"
    assert f["kind"] == "async_event"
    assert f["services"] == ["promotion"]
    assert f["api"]["exercised"] == [
        "promotion.v1.CreateVoucher",
        "promotion.v1.ReserveFlashSaleStock",
    ]
    assert f["status"] == "planned"
    assert not f.get("covered_by")
    text = " ".join(f["acceptance"]).lower()
    for word in ("postgres", "kafka", "flipt", "voucherchanged"):
        assert word in text


def test_duplicate_voucher_code_entry_scenario_concurrent_reserves_are_capped(by_id):
    f = by_id["promotion.duplicate-voucher-code-conflict"]
    assert f["persona"] == "admin"
    assert f["status"] == "planned"
    assert not f.get("covered_by")
    assert "promotion.v1.CreateVoucher" in f["api"]["exercised"]
    assert "AlreadyExists" in " ".join(f["acceptance"])


def test_no_note_cites_a_deleted_package_scenario_concurrent_reserves_are_capped(doc):
    stale = [f["id"] for f in doc["features"] if OLD_PACKAGE.search(f.get("notes", ""))]
    assert stale == []


def test_no_note_says_skipped_without_a_database_scenario_concurrent_reserves_are_capped(doc):
    bad = [f["id"] for f in doc["features"] if "skipped without a database" in f.get("notes", "")]
    assert bad == []


def test_concurrent_cap_entry_cites_new_packages_scenario_concurrent_reserves_are_capped(by_id):
    f = by_id["promotion.flash-stock-hold-concurrent-reserves-are-capped"]
    assert f["status"] == "not-testable"
    assert f["tests"]["unit"] == [
        "contexts/growth/promotion/internal/flashsale/flashsale_hold_test.go"
        "::TestReserveFlashSaleStockConcurrentCap"
    ]
    assert f["tests"]["integration"] == [
        "contexts/growth/promotion/internal/store/flashsale_hold_test.go::TestPostgresFlashHoldConcurrentCap"
    ]


def _tests_in(path: Path) -> set[str]:
    files = path.glob("*_test.go") if path.is_dir() else [path] if path.is_file() else []
    return {name for f in files for name in re.findall(r"^func (Test\w+)\(", f.read_text(), re.M)}


def _cited_in(note: str) -> list[tuple[str, str]]:
    cited, where = [], ""
    for m in CITATION.finditer(note):
        if m["path"]:
            unit = m["unit"] or "promotion"
            where = f"{PLACES.get(unit, unit)}/{m['path']}"
        else:
            cited.append((where, m["test"]))
    return cited


@pytest.mark.parametrize(
    ("note", "expected"),
    [
        ("`internal/store` `TestA`", [("contexts/growth/promotion/internal/store", "TestA")]),
        ("gateway `internal/edge` TestA.", [("edge/gateway/internal/edge", "TestA")]),
        ("edge/gateway/internal/edge TestA.", [("edge/gateway/internal/edge", "TestA")]),
        (
            "`edge/gateway/internal/edge/a_test.go` `TestA`, `TestB` and `TestC`; "
            "Postgres `internal/store` TestD",
            [
                ("edge/gateway/internal/edge/a_test.go", "TestA"),
                ("edge/gateway/internal/edge/a_test.go", "TestB"),
                ("edge/gateway/internal/edge/a_test.go", "TestC"),
                ("contexts/growth/promotion/internal/store", "TestD"),
            ],
        ),
        ("TestA without a location", [("", "TestA")]),
    ],
)
def test_citation_forms_scenario_concurrent_reserves_are_capped(note, expected):
    assert _cited_in(note) == expected


def test_every_cited_test_is_in_the_cited_package_scenario_concurrent_reserves_are_capped(doc):
    cited = []
    for f in doc["features"]:
        cited += [(f["id"], where, name) for where, name in _cited_in(f.get("notes", ""))]
        for refs in f.get("tests", {}).values():
            for ref in refs:
                path, _, name = ref.partition("::")
                if path.endswith("_test.go") and name:
                    cited.append((f["id"], path, name))
    assert cited
    assert [c for c in cited if not c[1] or c[2] not in _tests_in(ROOT / c[1])] == []


def test_existing_entries_kept_scenario_concurrent_reserves_are_capped(doc):
    assert len(doc["features"]) >= 114
    ids = [f["id"] for f in doc["features"]]
    assert len(ids) == len(set(ids))
