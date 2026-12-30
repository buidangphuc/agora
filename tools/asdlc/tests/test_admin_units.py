import json
from pathlib import Path

DATA = Path(__file__).resolve().parents[3] / "contracts" / "admin-units"


def load(name):
    return json.loads((DATA / name).read_text(encoding="utf-8"))


def current():
    return load("units.json")["provinces"]


def legacy_wards():
    for province in load("legacy.json")["provinces"]:
        for district in province["districts"]:
            for ward in district["wards"]:
                yield province["name"], district["name"], ward


def test_every_current_unit_has_its_own_code():
    provinces = current()
    wards = [w["code"] for p in provinces for w in p["wards"]]
    assert len(provinces) == len({p["code"] for p in provinces}) == 34
    assert len(wards) == len(set(wards)) == 3321
    assert all(len(p["code"]) == 2 and p["code"].isdigit() and p["wards"] for p in provinces)
    assert all(len(c) == 5 and c.isdigit() for c in wards)


def test_every_unit_has_a_name_and_a_known_type():
    for p in current():
        assert p["type"] in {"Tỉnh", "Thành phố"}
        assert p["name"] and not p["name"].startswith(p["type"])
        for w in p["wards"]:
            assert w["type"] in {"Phường", "Xã", "Đặc khu"}
            assert w["name"] and not w["name"].startswith(w["type"] + " ")


def test_the_two_inner_city_provinces_keep_their_codes():
    names = {p["code"]: p["name"] for p in current()}
    assert names["01"] == "Hà Nội"
    assert names["79"] == "Hồ Chí Minh"


def test_every_province_has_its_region():
    expected = {
        "north": "01 04 08 11 12 14 15 19 20 22 24 25 31 33 37",
        "central": "38 40 42 44 46 48 51 52 56 66 68",
        "south": "75 79 80 82 86 91 92 96",
    }
    regions = {}
    for p in current():
        regions.setdefault(p.get("region"), []).append(p["code"])
    assert regions == {region: codes.split() for region, codes in expected.items()}


def test_every_old_ward_leads_to_current_wards():
    known = {w["code"] for p in current() for w in p["wards"]}
    old = list(legacy_wards())
    assert len({p for p, _, _ in old}) == 63
    assert len({(p, d) for p, d, _ in old}) == 696
    assert len({(p, d, w["name"]) for p, d, w in old}) == len(old) == 10040
    for province, district, ward in old:
        assert 1 <= len(ward["to"]) <= 5, (province, district, ward)
        assert len(set(ward["to"])) == len(ward["to"])
        assert set(ward["to"]) <= known, (province, district, ward)


def test_every_current_ward_is_reached_from_an_old_one():
    reached = {code for _, _, w in legacy_wards() for code in w["to"]}
    assert reached == {w["code"] for p in current() for w in p["wards"]}


def test_an_old_province_leads_to_one_current_province():
    parent = {w["code"]: p["code"] for p in current() for w in p["wards"]}
    targets = {}
    for province, _, ward in legacy_wards():
        targets.setdefault(province, set()).update(parent[c] for c in ward["to"])
    assert {p for p, t in targets.items() if len(t) != 1} == set()
    assert targets["Tỉnh Bình Dương"] == targets["Tỉnh Bà Rịa - Vũng Tàu"] == {"79"}
