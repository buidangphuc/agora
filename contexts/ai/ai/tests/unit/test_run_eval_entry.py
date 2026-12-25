"""The eval gate: `make eval` over the assistant cases."""

import json
import re
import shlex
from argparse import Namespace
from pathlib import Path

import pytest

from app.modules.ai.evals.runner import EvalCase, EvalTargetResult
from scripts import run_eval
from scripts.run_eval import DEFAULT_CASES, _run
from tests.factories import build_test_settings

_ROOT = Path(__file__).parents[2]
_GATE_CASES = ("evals/assistant_grounding.jsonl", "evals/assistant_l1.jsonl")


def _make_eval_runs() -> list[list[str]]:
    makefile = (_ROOT / "Makefile").read_text(encoding="utf-8")
    recipe = re.search(r"^eval:.*\n((?:\t.*\n)+)", makefile, flags=re.MULTILINE)
    assert recipe is not None
    return [
        shlex.split(line.split("scripts.run_eval", 1)[1])
        for line in recipe.group(1).splitlines()
    ]


def _exit_code(argv: list[str]) -> object:
    with pytest.raises(SystemExit) as caught:
        run_eval.main(argv)
    return caught.value.code


@pytest.fixture(autouse=True)
def offline_settings(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(run_eval, "get_settings", build_test_settings)
    monkeypatch.delenv("UPSTREAM_EVAL_ADDR", raising=False)


def test_make_eval_grades_the_assistant_cases(capsys):
    summaries = []
    for argv in _make_eval_runs():
        assert _exit_code(argv) == 0
        summaries.append(json.loads(capsys.readouterr().out.splitlines()[-1]))

    expected = [
        len((_ROOT / cases).read_text(encoding="utf-8").splitlines())
        for cases in _GATE_CASES
    ]
    assert [s["cases"] for s in summaries] == expected
    assert [s["pass_rate"] for s in summaries] == [1.0, 1.0]
    assert [s["skipped_judge"] for s in summaries] == [0, 0]


@pytest.mark.parametrize("run", range(len(_GATE_CASES)), ids=_GATE_CASES)
def test_make_eval_fails_when_one_case_breaks(run, monkeypatch, capsys):
    answer = run_eval._assistant_target
    broken: list[str] = []

    async def one_ungrounded_reply(case: EvalCase) -> EvalTargetResult:
        result = await answer(case)
        if not broken:
            broken.append(case.id)
            result.output["reply_text"] += " **Hàng lạ** chỉ 1.234.567đ"
        return result

    monkeypatch.setattr(run_eval, "_assistant_target", one_ungrounded_reply)

    code = _exit_code(_make_eval_runs()[run])

    summary = json.loads(capsys.readouterr().out.splitlines()[-1])
    assert len(broken) == 1
    assert [failure.split()[0] for failure in summary["failures"]] == broken
    assert code == 1


async def test_a_judge_case_is_skipped_without_a_judge_model(tmp_path, capsys):
    cases = tmp_path / "cases.jsonl"
    cases.write_text(
        "\n".join(
            json.dumps(
                {
                    "id": kind,
                    "input": {"message": "xin chào"},
                    "expected": expected,
                    "metadata": {"evaluator": kind},
                }
            )
            for kind, expected in (("contains", "sản phẩm"), ("judge", "is polite"))
        ),
        encoding="utf-8",
    )

    code = await _run(
        Namespace(cases=str(cases), min_score=1.0), settings=build_test_settings()
    )

    summary = json.loads(capsys.readouterr().out.splitlines()[-1])
    assert (summary["scored"], summary["skipped_judge"]) == (1, 1)
    assert code == 0


async def test_eval_gate_fails_below_threshold():
    exit_code = await _run(
        Namespace(cases=DEFAULT_CASES, min_score=1.01), settings=build_test_settings()
    )
    assert exit_code == 1
