import importlib.util
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
UNITS = json.loads((ROOT / "contracts/admin-units/units.json").read_text(encoding="utf-8"))["provinces"]
WARDS = {int(p["code"]): {w["code"] for w in p["wards"]} for p in UNITS}


def seeded_buyers():
    spec = importlib.util.spec_from_file_location("seed_full", ROOT / "tools/seed/seed_full_marketplace.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module.BUYERS_DATA


def refused(buyers):
    return [
        f"{b['ward_code']} is not in province {b['province']}"
        for b in buyers
        if b["ward_code"] not in WARDS.get(b["province"], ())
    ]


def test_seeded_addresses_use_known_units():
    data = ROOT / "e2e/test-data"
    exported = json.loads((data / "marketplace_full_seed.json").read_text(encoding="utf-8"))["buyers"]
    listed = json.loads((data / "buyers.json").read_text(encoding="utf-8"))
    buyers = listed["buyers"] if isinstance(listed, dict) else listed
    assert len(seeded_buyers()) == len(exported) == 10
    assert refused(seeded_buyers() + exported + buyers) == []


def test_a_ward_of_another_province_is_reported():
    buyer = {**seeded_buyers()[0], "province": 48}
    assert refused([buyer]) == ["00008 is not in province 48"]
