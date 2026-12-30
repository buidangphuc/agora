import argparse
import json
import re
import unicodedata
from pathlib import Path

TYPES = ("Thành phố", "Đặc khu", "Phường", "Tỉnh", "Xã")
REGIONS = {
    "north": ("01", "04", "08", "11", "12", "14", "15", "19", "20", "22", "24", "25", "31", "33", "37"),
    "central": ("38", "40", "42", "44", "46", "48", "51", "52", "56", "66", "68"),
    "south": ("75", "79", "80", "82", "86", "91", "92", "96"),
}
REGION_OF = {code: region for region, codes in REGIONS.items() for code in codes}


def plain(text):
    text = text.replace("đ", "d").replace("Đ", "D")
    text = "".join(c for c in unicodedata.normalize("NFD", text) if not unicodedata.combining(c))
    return re.sub(r"[^a-z0-9]", "", text.lower())


def split(full):
    full = " ".join(full.split())
    for kind in TYPES:
        if full.lower().startswith(kind.lower() + " "):
            return kind, full[len(kind) + 1 :]
    raise ValueError(f"unknown type in {full!r}")


def find(name, wards):
    accented = unicodedata.normalize("NFC", name).lower()
    short = split(name)[1]
    tests = (
        lambda w: unicodedata.normalize("NFC", w["FullName"]).lower() == accented,
        lambda w: plain(w["FullName"]) == plain(name),
        lambda w: split(w["FullName"])[1].lower() == short.lower(),
        lambda w: plain(split(w["FullName"])[1]) == plain(short),
    )
    for matches in tests:
        hits = [w["Code"] for w in wards if matches(w)]
        if len(hits) == 1:
            return hits[0]
        if hits:
            raise ValueError(f"{name!r} matches {hits}")
    raise ValueError(f"no code for {name!r}")


def build(codes, names, old, converter):
    provinces = []
    for p in codes:
        kind, name = split(p["FullName"])
        wards = [dict(zip(("type", "name"), split(w["FullName"])), code=w["Code"]) for w in p["Wards"]]
        provinces.append({"code": p["Code"], "type": kind, "name": name, "region": REGION_OF[p["Code"]], "wards": wards})
    by_name = {plain(split(p["FullName"])[1]): p for p in codes}
    ward_code = {}
    for key, p in names["DICT_PROVINCE"].items():
        source = by_name[plain(split(p["province"])[1])]
        for table in ("DICT_PROVINCE_WARD_NO_ACCENTED", "DICT_PROVINCE_WARD_ACCENTED"):
            for ward_key, w in names[table].get(key, {}).items():
                ward_code[key, ward_key] = find(w["ward"], source["Wards"])
    targets = {}
    for key, wards in converter["DICT_PROVINCE_WARD_NO_DIVIDED"].items():
        for ward_key, old_keys in wards.items():
            for old_key in old_keys:
                targets[old_key] = [ward_code[key, ward_key]]
    for key, wards in converter["DICT_PROVINCE_WARD_DIVIDED"].items():
        for old_key, choices in wards.items():
            choices = sorted(choices, key=lambda c: not c["isDefaultNewWard"])
            targets[old_key] = [ward_code[key, c["newWardKey"]] for c in choices]
    legacy = []
    for pk, p in old["DICT_PROVINCE"].items():
        districts = []
        for dk, d in old["DICT_PROVINCE_DISTRICT"][pk].items():
            wards = {}
            for table in ("DICT_PROVINCE_DISTRICT_WARD_NO_ACCENTED", "DICT_PROVINCE_DISTRICT_WARD_ACCENTED"):
                for wk, w in old[table].get(pk, {}).get(dk, {}).items():
                    empty = wk == "NaN"
                    wards["" if empty else w["ward"]] = targets[f"{pk}_{dk}_{'' if empty else wk}"]
            districts.append({"name": d["district"], "wards": [{"name": n, "to": t} for n, t in wards.items()]})
        legacy.append({"name": p["province"], "districts": districts})
    return {"provinces": provinces}, {"provinces": legacy}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--codes", type=Path, required=True)
    parser.add_argument("--mapping", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    a = parser.parse_args()
    read = lambda path: json.loads(path.read_text(encoding="utf-8"))
    units, legacy = build(
        read(a.codes),
        read(a.mapping / "parser_from_2025.json"),
        read(a.mapping / "parser_legacy.json"),
        read(a.mapping / "converter_2025.json"),
    )
    for name, data in (("units.json", units), ("legacy.json", legacy)):
        text = json.dumps(data, ensure_ascii=False, separators=(",", ":"), sort_keys=True)
        (a.out / name).write_text(text + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
