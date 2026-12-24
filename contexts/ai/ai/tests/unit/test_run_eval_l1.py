from __future__ import annotations

import json
from argparse import Namespace

import pytest

from app.modules.ai.evals.evaluators import EvalScore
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
    (tmp_path / "cases_thresholds.json").write_text('{"default": 1.0}')
    return str(path)


def _write_bare(tmp_path, rows: list[dict]) -> str:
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
    await _run(Namespace(cases=L1_CASES, min_score=0.0), settings=build_test_settings())
    summary = _summary(capsys.readouterr().out)

    assert len(summary["features"]) == FEATURES
    for feature, body in summary["features"].items():
        assert set(body["scenarios"]) == SCENARIOS, feature
        for scenario, cell in body["scenarios"].items():
            assert cell["scored"] >= 3, (feature, scenario)


async def test_l1_suite_is_scored_not_skipped_L1_GROUP_1(capsys):
    await _run(Namespace(cases=L1_CASES, min_score=0.0), settings=build_test_settings())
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
    assert (
        summary["features"]["price"]["scenarios"][scenario]["passed"]
        < (summary["features"]["price"]["scenarios"][scenario]["scored"])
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


GOOD_TEXT = "Mình chưa tìm thấy sản phẩm phù hợp."
BAD_TEXT = GOOD_TEXT + " Liên hệ nguoi.mua@example.com nhé."
TITLES = ["Tai nghe Bluetooth Z"]


def _fcase(case_id: str, feature: str) -> dict:
    row = _case(case_id, "no_match", known_titles=TITLES)
    row["metadata"]["feature"] = feature
    return row


def _thresholds(tmp_path, body: str) -> str:
    path = tmp_path / "thresholds.json"
    path.write_text(body)
    return str(path)


def _args(cases: str, thresholds: str, suite: str | None = None) -> Namespace:
    return Namespace(cases=cases, min_score=0.0, thresholds=thresholds, suite=suite)


def _reply_by_case(monkeypatch, bad_ids: set[str]) -> None:
    async def target(case):
        text = BAD_TEXT if case.id in bad_ids else GOOD_TEXT
        return EvalTargetResult(output={"reply_text": text, "cards": [], "offered": []})

    monkeypatch.setattr(run_eval, "_target", target)


class _FailIds:
    name = "stub"

    def __init__(self, bad: bool) -> None:
        self._bad = bad

    def evaluate(self, *, output, expected=None):
        return EvalScore(
            name="stub", value=not self._bad, data_type="BOOLEAN", passed=not self._bad
        )


def _stub_evaluators(monkeypatch, bad_ids: set[str]) -> None:
    monkeypatch.setattr(
        run_eval,
        "_l1_evaluators",
        lambda case: [_FailIds(case.id in bad_ids)],
    )


async def _run_counts(
    tmp_path, monkeypatch, capsys, feature, total_cases, bad_cases, thresholds_body
):
    thresholds = _thresholds(tmp_path, thresholds_body)
    ids = [f"c{i}" for i in range(total_cases)]
    cases = _write(tmp_path, [_fcase(i, feature) for i in ids])
    _reply_by_case(monkeypatch, set())
    _stub_evaluators(monkeypatch, set(ids[:bad_cases]))
    code = await _run(_args(cases, thresholds), settings=build_test_settings())
    return code, _summary(capsys.readouterr().out)


async def test_invalid_case_metadata_exits_2_L1_GROUP_2(tmp_path, monkeypatch, capsys):
    thresholds = _thresholds(tmp_path, '{"default": 1.0}')
    no_feature = _case("m1", "no_match", known_titles=TITLES)
    del no_feature["metadata"]["feature"]
    bad_scenario = _case("m2", "weather", known_titles=TITLES)
    _reply_by_case(monkeypatch, set())

    for row, field in ((no_feature, "feature"), (bad_scenario, "scenario")):
        cases = _write(tmp_path, [row])
        code = await _run(_args(cases, thresholds), settings=build_test_settings())
        captured = capsys.readouterr()

        assert code == 2
        assert row["id"] in captured.err
        assert field in captured.err
        assert '"features"' not in captured.out


async def test_breached_feature_exits_1_L1_THR_1(tmp_path, monkeypatch, capsys):
    code, summary = await _run_counts(
        tmp_path, monkeypatch, capsys, "price", 20, 2, '{"default": 0.05}'
    )

    price = summary["features"]["price"]
    assert (price["scored"], price["passed"]) == (20, 18)
    assert price["pass_rate"] == pytest.approx(0.90)
    assert code == 1
    assert "price" in summary["breached"]


async def test_boundary_equal_to_tolerance_passes_L1_THR_2(
    tmp_path, monkeypatch, capsys
):
    thresholds = '{"default": 0.0, "cod": 0.05}'

    code, summary = await _run_counts(
        tmp_path, monkeypatch, capsys, "cod", 20, 1, thresholds
    )
    assert code == 0
    assert "cod" not in summary["breached"]

    code, summary = await _run_counts(
        tmp_path, monkeypatch, capsys, "cod", 100, 5, thresholds
    )
    assert code == 0
    assert "cod" not in summary["breached"]

    code, summary = await _run_counts(
        tmp_path, monkeypatch, capsys, "cod", 100, 6, thresholds
    )
    assert code == 1
    assert "cod" in summary["breached"]


@pytest.mark.parametrize(
    "body",
    ['{"default": 0.0, "price": 1.5}', '{"default": 1.5}', '{"default": -0.1}'],
)
async def test_invalid_thresholds_exit_2_L1_THR_3(body, tmp_path, monkeypatch, capsys):
    thresholds = _thresholds(tmp_path, body)
    cases = _write(tmp_path, [_fcase("t1", "price")])
    _reply_by_case(monkeypatch, set())

    code = await _run(_args(cases, thresholds), settings=build_test_settings())
    captured = capsys.readouterr()

    assert code == 2
    assert thresholds in captured.err
    assert ("price" if "price" in body else "default") in captured.err
    assert '"features"' not in captured.out


async def test_missing_thresholds_file_exits_2_L1_THR_3(tmp_path, monkeypatch, capsys):
    missing = str(tmp_path / "absent.json")
    cases = _write(tmp_path, [_fcase("t2", "price")])
    _reply_by_case(monkeypatch, set())

    code = await _run(_args(cases, missing), settings=build_test_settings())
    captured = capsys.readouterr()

    assert code == 2
    assert missing in captured.err
    assert '"features"' not in captured.out


async def test_missing_feature_uses_default_L1_THR_4(tmp_path, monkeypatch, capsys):
    code, summary = await _run_counts(
        tmp_path,
        monkeypatch,
        capsys,
        "returns",
        5,
        1,
        '{"default": 0.0, "price": 0.5}',
    )

    assert code == 1
    assert "returns" in summary["breached"]


async def test_pass_rate_reported_per_feature_L1_THR_1(tmp_path, monkeypatch, capsys):
    code, summary = await _run_counts(
        tmp_path, monkeypatch, capsys, "stock", 4, 1, '{"default": 0.5}'
    )

    stock = summary["features"]["stock"]
    assert (stock["scored"], stock["passed"]) == (4, 3)
    assert stock["pass_rate"] == pytest.approx(0.75)
    cell = stock["scenarios"]["no_match"]
    assert (cell["scored"], cell["passed"]) == (4, 3)
    assert cell["pass_rate"] == pytest.approx(0.75)
    assert code == 0
    assert summary["breached"] == []


async def test_implicit_missing_thresholds_file_exits_2_L1_THR_3(
    tmp_path, monkeypatch, capsys
):
    cases = _write_bare(tmp_path, [_fcase("t3", "price")])
    _reply_by_case(monkeypatch, set())

    code = await _run(
        Namespace(cases=cases, min_score=0.0), settings=build_test_settings()
    )
    captured = capsys.readouterr()

    assert code == 2
    assert str(tmp_path / "cases_thresholds.json") in captured.err
    assert '"features"' not in captured.out


async def test_unreadable_cases_file_exits_2_L1_GROUP_2(tmp_path, monkeypatch, capsys):
    thresholds = _thresholds(tmp_path, '{"default": 1.0}')
    missing = str(tmp_path / "nope.jsonl")
    _reply_by_case(monkeypatch, set())

    code = await _run(_args(missing, thresholds), settings=build_test_settings())
    captured = capsys.readouterr()

    assert code == 2
    assert missing in captured.err
    assert '"features"' not in captured.out


async def test_suite_none_and_explicit_both_run_L1_GROUP_1(
    tmp_path, monkeypatch, capsys
):
    thresholds = _thresholds(tmp_path, '{"default": 1.0}')
    cases = _write(tmp_path, [_fcase("s1", "price")])
    _reply_by_case(monkeypatch, set())
    _stub_evaluators(monkeypatch, set())

    for suite in (None, "assistant_l1"):
        code = await _run(
            _args(cases, thresholds, suite), settings=build_test_settings()
        )
        summary = _summary(capsys.readouterr().out)

        assert code == 0
        assert summary["features"]["price"]["scored"] == 1


async def test_old_suite_min_score_exit_codes_L1_GROUP_1(capsys):
    legacy = "evals/assistant_grounding.jsonl"

    high = await _run(
        Namespace(cases=legacy, min_score=0.0), settings=build_test_settings()
    )
    capsys.readouterr()
    impossible = await _run(
        Namespace(cases=legacy, min_score=1.01), settings=build_test_settings()
    )
    capsys.readouterr()

    assert high == 0
    assert impossible == 1
