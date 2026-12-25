import importlib.util
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
LISTED = json.loads((ROOT / "contracts/variant-options/options.json").read_text(encoding="utf-8"))
GROUPS = {f"VARIANT_OPTION_GROUP_{group['id'].upper()}": group for group in LISTED["groups"]}


def load_seed():
    spec = importlib.util.spec_from_file_location("seed_full", ROOT / "tools/seed/seed_full_marketplace.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def refusal(option, category):
    group = GROUPS[option["group"]]
    if "value" in option:
        slugs = {
            value["slug"]
            for listed in group["sets"]
            if category in listed["categories"]
            for value in listed["values"]
        }
        return None if option["value"] in slugs else f"{option['value']} is not a {group['id']} of {category}"
    text = option["custom_text"]
    return None if 0 < len(text.strip()) <= LISTED["customTextMaxLength"] else f"bad custom text {text!r}"


def test_every_seeded_variant_has_options_listing_accepts():
    refused = []
    for product in load_seed().PRODUCTS_CATALOG:
        for variant in product["variants"]:
            options = variant.get("options") or []
            groups = [option["group"] for option in options]
            if not options or len(groups) != len(set(groups)) or "name" in variant:
                refused.append(f"{variant['sku']}: options {options}, name {variant.get('name')}")
            refused += [f"{variant['sku']}: {why}" for o in options if (why := refusal(o, product["category_id"]))]
    assert refused == []


def test_variants_of_one_seeded_product_differ():
    for product in load_seed().PRODUCTS_CATALOG:
        seen = [json.dumps(variant.get("options"), sort_keys=True) for variant in product["variants"]]
        assert len(seen) == len(set(seen)), product["title"]
