from __future__ import annotations

import json
from argparse import Namespace

import pytest

from app.modules.ai.evals.runner import EvalTargetResult
from scripts import run_eval
from scripts.run_eval import _run
from tests.factories import build_test_settings

L1_CASES = "evals/assistant_l1.jsonl"
FEATURES = 5
SCENARIOS = {"one_match", "many_matches", "no_match", "out_of_scope"}


def _summary(out: str) -> dict:
    return json.loads(out[out.index("{") :])


def _case(case_id: str, scenario: str, **input_extra) -> dict:
    return {
        "id": case_id,
        "input": {
            "message": "thời tiết hôm nay",
            "cards": [],
            "lang": "vi",
            **input_extra,
        },
        "expected": "",
        "metadata": {
            "evaluator": "l1",
            "feature": "price",
            "scenario": scenario,
            "lang": "vi",
        },
    }


def _write(tmp_path, rows: list[dict]) -> str:
    path = tmp_path / "cases.jsonl"
    path.write_text("\n".join(json.dumps(r, ensure_ascii=False) for r in rows))
    return str(path)


def _reply(monkeypatch, text: str, cards: list[dict]) -> None:
    async def target(case):
        return EvalTargetResult(
            output={"reply_text": text, "cards": cards, "offered": []}
        )

    monkeypatch.setattr(run_eval, "_target", target)


async def test_summary_groups_by_feature_and_scenario_L1_GROUP_1(capsys):
    await _run(
        Namespace(cases=L1_CASES, min_score=0.0), settings=build_test_settings()
    )
    summary = _summary(capsys.readouterr().out)

    assert len(summary["features"]) == FEATURES
    for feature, body in summary["features"].items():
        assert set(body["scenarios"]) == SCENARIOS, feature
        for scenario, cell in body["scenarios"].items():
            assert cell["scored"] >= 3, (feature, scenario)


async def test_l1_suite_is_scored_not_skipped_L1_GROUP_1(capsys):
    await _run(
        Namespace(cases=L1_CASES, min_score=0.0), settings=build_test_settings()
    )
    summary = _summary(capsys.readouterr().out)

    assert summary["skipped_judge"] == 0
    assert summary["scored"] >= 60


@pytest.mark.parametrize("scenario", ["no_match", "out_of_scope"])
async def test_none_and_out_of_scope_reject_cards_L1_GROUP_3(
    scenario, tmp_path, monkeypatch, capsys
):
    path = _write(
        tmp_path, [_case("c1", scenario, known_titles=["Tai nghe Bluetooth Z"])]
    )
    card = {"listing_id": "z-1", "title": "Tai nghe Bluetooth Z", "price": 350000}
    _reply(monkeypatch, "Mình có **Tai nghe Bluetooth Z**.", [card])

    code = await _run(
        Namespace(cases=path, min_score=0.0), settings=build_test_settings()
    )
    summary = _summary(capsys.readouterr().out)

    assert code == 0
    assert summary["features"]["price"]["scenarios"][scenario]["passed"] < (
        summary["features"]["price"]["scenarios"][scenario]["scored"]
    )
    assert any("c1" in f for f in summary["failures"])


@pytest.mark.parametrize("scenario", ["no_match", "out_of_scope"])
async def test_known_title_in_text_without_cards_fails_L1_GROUP_3(
    scenario, tmp_path, monkeypatch, capsys
):
    path = _write(
        tmp_path, [_case("c2", scenario, known_titles=["Tai nghe Bluetooth Z"])]
    )
    _reply(monkeypatch, "Bạn xem Tai nghe Bluetooth Z nhé.", [])

    await _run(Namespace(cases=path, min_score=0.0), settings=build_test_settings())
    summary = _summary(capsys.readouterr().out)

    assert any("c2" in f for f in summary["failures"])


@pytest.mark.parametrize("scenario", ["no_match", "out_of_scope"])
async def test_no_cards_no_known_title_passes_L1_GROUP_3(
    scenario, tmp_path, monkeypatch, capsys
):
    path = _write(
        tmp_path, [_case("c3", scenario, known_titles=["Tai nghe Bluetooth Z"])]
    )
    _reply(monkeypatch, "Mình chưa tìm thấy sản phẩm phù hợp.", [])

    code = await _run(
        Namespace(cases=path, min_score=1.0), settings=build_test_settings()
    )
    summary = _summary(capsys.readouterr().out)

    assert code == 0
    assert summary["failures"] == []
    assert summary["features"]["price"]["scenarios"][scenario]["scored"] >= 1


@pytest.mark.parametrize("scenario", ["no_match", "out_of_scope"])
async def test_missing_known_titles_exits_2_L1_GROUP_3(
    scenario, tmp_path, monkeypatch, capsys
):
    path = _write(tmp_path, [_case("c4", scenario)])
    _reply(monkeypatch, "Mình chưa tìm thấy.", [])

    code = await _run(
        Namespace(cases=path, min_score=0.0), settings=build_test_settings()
    )
    captured = capsys.readouterr()

    assert code == 2
    assert "c4" in captured.err
    assert "known_titles" in captured.err
