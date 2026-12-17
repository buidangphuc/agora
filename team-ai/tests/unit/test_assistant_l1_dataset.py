from __future__ import annotations

import json
import re
from collections import Counter
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CASES = ROOT / "evals" / "assistant_l1.jsonl"
THRESHOLDS = ROOT / "evals" / "assistant_l1_thresholds.json"
MAKEFILE = ROOT / "Makefile"

FEATURES = ("price", "stock", "returns", "cod", "general")
SCENARIOS = ("one_match", "many_matches", "no_match", "out_of_scope")
EMPTY = ("no_match", "out_of_scope")


def _cases() -> list[dict]:
    assert CASES.is_file(), "L1-GROUP-1: evals/assistant_l1.jsonl is missing"
    return [
        json.loads(line)
        for line in CASES.read_text(encoding="utf-8").splitlines()
        if line.strip()
    ]


def test_l1_group_1_every_cell_has_at_least_three_cases():
    counts = Counter(
        (c["metadata"]["feature"], c["metadata"]["scenario"]) for c in _cases()
    )
    expected = {(f, s) for f in FEATURES for s in SCENARIOS}
    assert set(counts) == expected
    short = {cell: n for cell, n in counts.items() if n < 3}
    assert not short


def test_l1_group_1_ids_unique_and_metadata_valid():
    cases = _cases()
    ids = [c["id"] for c in cases]
    assert len(ids) == len(set(ids))
    for c in cases:
        assert c["metadata"]["feature"] in FEATURES, c["id"]
        assert c["metadata"]["scenario"] in SCENARIOS, c["id"]
        assert c["metadata"].get("lang", c["input"].get("lang", "vi")) in (
            "vi",
            "en",
        ), c["id"]
        assert c["input"]["message"].strip(), c["id"]


def test_l1_group_1_card_shape_matches_scenario():
    for c in _cases():
        scenario = c["metadata"]["scenario"]
        cards = c["input"]["cards"]
        if scenario == "one_match":
            assert len(cards) == 1, c["id"]
        elif scenario == "many_matches":
            assert len(cards) >= 2, c["id"]
        else:
            assert cards == [], c["id"]


def test_l1_group_1_card_prices_have_at_most_eight_digits():
    for c in _cases():
        for card in c["input"]["cards"]:
            assert isinstance(card["price"], int), c["id"]
            assert 0 < card["price"] < 10**8, c["id"]
            assert re.fullmatch(r"\d{1,8}", str(card["price"])), c["id"]


def test_l1_group_1_stock_facts_refer_to_offered_cards():
    for c in _cases():
        stock = c["input"].get("stock")
        if stock is None:
            continue
        offered = {card["listing_id"] for card in c["input"]["cards"]}
        assert set(stock) <= offered, c["id"]
        assert all(isinstance(v, int) and v >= 0 for v in stock.values()), c["id"]


def test_l1_group_3_empty_scenarios_carry_known_titles():
    seen = 0
    for c in _cases():
        if c["metadata"]["scenario"] not in EMPTY:
            continue
        seen += 1
        titles = c["input"].get("known_titles")
        assert isinstance(titles, list) and titles, c["id"]
        assert all(isinstance(t, str) and t.strip() for t in titles), c["id"]
    assert seen >= 3 * len(FEATURES) * len(EMPTY)


def test_l1_group_3_known_titles_not_offered_on_cards():
    for c in _cases():
        offered = {card["title"].lower() for card in c["input"]["cards"]}
        for t in c["input"].get("known_titles", []):
            assert t.lower() not in offered, c["id"]


def test_l1_group_1_thresholds_file_valid():
    assert THRESHOLDS.is_file(), (
        "L1-GROUP-1: evals/assistant_l1_thresholds.json is missing"
    )
    data = json.loads(THRESHOLDS.read_text(encoding="utf-8"))
    assert "default" in data
    assert set(data) <= {"default", *FEATURES}
    for key, rate in data.items():
        assert isinstance(rate, int | float) and not isinstance(rate, bool), key
        assert 0 <= rate <= 1, key


def test_l1_group_1_make_eval_runs_the_l1_suite():
    text = MAKEFILE.read_text(encoding="utf-8")
    eval_block = text.split("\neval:", 1)[1].split("\n\n", 1)[0]
    assert "assistant_l1.jsonl" in eval_block
