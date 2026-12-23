from __future__ import annotations

import json
import socket
import time
from argparse import Namespace
from concurrent import futures

import grpc
import pytest

from app.modules.ai.evals.evaluators import EvalScore
from app.modules.ai.evals.runner import EvalTargetResult
from scripts import run_eval
from scripts.run_eval import _run
from tests.factories import build_test_settings

REPLY_TEXT = "ZZ-REPLY-TEXT-MUST-NOT-LEAK"
CASE_PREFIX = "zz-case-id"
PINNED_REQUEST = {"run_id", "commit_sha", "suite", "results"}
PINNED_RESULT = {"feature", "passed", "total", "tolerated_failure_rate"}


def _stubs():
    from app.transport.grpc._pb.platform.eval.v1 import eval_pb2, eval_pb2_grpc

    return eval_pb2, eval_pb2_grpc


class _Recorder:
    def __init__(self, abort_code: grpc.StatusCode | None = None) -> None:
        self.requests: list = []
        self.metadata: list[dict] = []
        self.abort_code = abort_code

    def start(self) -> tuple[grpc.Server, str]:
        pb2, pb2_grpc = _stubs()
        outer = self

        class Servicer(pb2_grpc.EvalAdminServiceServicer):
            def RecordEvalRun(self, request, context):
                outer.requests.append(request)
                outer.metadata.append(dict(context.invocation_metadata()))
                if outer.abort_code is not None:
                    context.abort(outer.abort_code, "nope")
                return pb2.RecordEvalRunResponse()

        server = grpc.server(futures.ThreadPoolExecutor(max_workers=2))
        pb2_grpc.add_EvalAdminServiceServicer_to_server(Servicer(), server)
        port = server.add_insecure_port("127.0.0.1:0")
        server.start()
        return server, f"127.0.0.1:{port}"


@pytest.fixture
def recorder():
    started: list[grpc.Server] = []

    def make(abort_code: grpc.StatusCode | None = None):
        rec = _Recorder(abort_code)
        server, addr = rec.start()
        started.append(server)
        rec.addr = addr
        return rec

    yield make
    for server in started:
        server.stop(0)


def _closed_addr() -> str:
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return f"127.0.0.1:{s.getsockname()[1]}"


class _Stub:
    name = "stub"

    def __init__(self, bad: bool) -> None:
        self._bad = bad

    def evaluate(self, *, output, expected=None):
        return EvalScore(
            name="stub", value=not self._bad, data_type="BOOLEAN", passed=not self._bad
        )


def _case(case_id: str, feature: str) -> dict:
    return {
        "id": case_id,
        "input": {"message": "m", "cards": [], "lang": "vi"},
        "expected": "",
        "metadata": {
            "evaluator": "l1",
            "feature": feature,
            "scenario": "one_match",
            "lang": "vi",
        },
    }


def _setup(tmp_path, monkeypatch, *, bad: int, total: int = 4, threshold="0.05"):
    rows = [_case(f"{CASE_PREFIX}-{i}", "price") for i in range(total)]
    cases = tmp_path / "assistant_l1.jsonl"
    cases.write_text("\n".join(json.dumps(r) for r in rows))
    thresholds = tmp_path / "t.json"
    thresholds.write_text(json.dumps({"default": float(threshold)}))
    bad_ids = {f"{CASE_PREFIX}-{i}" for i in range(bad)}

    async def target(case):
        return EvalTargetResult(
            output={"reply_text": REPLY_TEXT, "cards": [], "offered": []}
        )

    monkeypatch.setattr(run_eval, "_target", target)
    monkeypatch.setattr(
        run_eval, "_l1_evaluators", lambda case: [_Stub(case.id in bad_ids)]
    )
    return str(cases), str(thresholds)


async def _go(cases: str, thresholds: str, suite: str | None = None) -> int:
    return await _run(
        Namespace(cases=cases, min_score=0.0, thresholds=thresholds, suite=suite),
        settings=build_test_settings(),
    )


async def test_unreachable_warns_and_keeps_exit_code_L1_POST_2(
    tmp_path, monkeypatch, capsys
):
    cases, thresholds = _setup(tmp_path, monkeypatch, bad=0)
    monkeypatch.setenv("UPSTREAM_EVAL_ADDR", _closed_addr())

    started = time.monotonic()
    code = await _go(cases, thresholds)
    elapsed = time.monotonic() - started

    assert code == 0
    assert elapsed < 3.5
    assert "eval unreachable" in capsys.readouterr().err


@pytest.mark.parametrize(
    "status", [grpc.StatusCode.PERMISSION_DENIED, grpc.StatusCode.UNAUTHENTICATED]
)
async def test_rejected_principal_warns_and_keeps_breach_exit_L1_POST_3(
    status, tmp_path, monkeypatch, capsys, recorder
):
    cases, thresholds = _setup(tmp_path, monkeypatch, bad=2)
    rec = recorder(status)
    monkeypatch.setenv("UPSTREAM_EVAL_ADDR", rec.addr)

    code = await _go(cases, thresholds)
    err = capsys.readouterr().err

    assert code == 1
    assert len(rec.requests) == 1
    assert status.name in err


async def test_rejected_principal_keeps_exit_0_when_thresholds_hold_L1_POST_3(
    tmp_path, monkeypatch, capsys, recorder
):
    cases, thresholds = _setup(tmp_path, monkeypatch, bad=0)
    rec = recorder(grpc.StatusCode.PERMISSION_DENIED)
    monkeypatch.setenv("UPSTREAM_EVAL_ADDR", rec.addr)

    assert await _go(cases, thresholds) == 0
    assert "PERMISSION_DENIED" in capsys.readouterr().err


async def test_payload_has_only_pinned_fields_L1_POST_4(
    tmp_path, monkeypatch, capsys, recorder
):
    cases, thresholds = _setup(tmp_path, monkeypatch, bad=1, total=4)
    rec = recorder()
    monkeypatch.setenv("UPSTREAM_EVAL_ADDR", rec.addr)
    monkeypatch.setenv("COMMIT_SHA", "abc123")

    code = await _go(cases, thresholds)
    captured = capsys.readouterr()

    assert code == 1
    assert len(rec.requests) == 1
    req = rec.requests[0]
    assert {f.name for f, _ in req.ListFields()} <= PINNED_REQUEST
    assert req.run_id
    assert req.commit_sha == "abc123"
    assert req.suite == "assistant_l1"
    assert len(req.results) == 1
    result = req.results[0]
    assert {f.name for f, _ in result.ListFields()} <= PINNED_RESULT
    assert (result.feature, result.passed, result.total) == ("price", 3, 4)
    assert result.tolerated_failure_rate == pytest.approx(0.05)
    raw = req.SerializeToString()
    assert REPLY_TEXT.encode() not in raw
    assert CASE_PREFIX.encode() not in raw
    assert REPLY_TEXT not in captured.out + captured.err


async def test_principal_metadata_is_service_team_ai_with_eval_run_L1_POST_4(
    tmp_path, monkeypatch, recorder
):
    cases, thresholds = _setup(tmp_path, monkeypatch, bad=0)
    rec = recorder()
    monkeypatch.setenv("UPSTREAM_EVAL_ADDR", rec.addr)

    await _go(cases, thresholds)

    md = rec.metadata[0]
    assert md["x-principal-id"] == "service-team-ai"
    assert md["x-principal-type"] == "service"
    assert "eval.run" in md["x-principal-scopes"].split(",")


async def test_suite_flag_is_posted_L1_POST_4(tmp_path, monkeypatch, recorder):
    cases, thresholds = _setup(tmp_path, monkeypatch, bad=0)
    rec = recorder()
    monkeypatch.setenv("UPSTREAM_EVAL_ADDR", rec.addr)

    await _go(cases, thresholds, suite="custom-suite")

    assert rec.requests[0].suite == "custom-suite"


async def test_run_id_is_stable_per_commit_and_suite_L1_POST_5(
    tmp_path, monkeypatch, recorder
):
    cases, thresholds = _setup(tmp_path, monkeypatch, bad=0)
    rec = recorder()
    monkeypatch.setenv("UPSTREAM_EVAL_ADDR", rec.addr)
    monkeypatch.setenv("COMMIT_SHA", "abc123")

    await _go(cases, thresholds)
    await _go(cases, thresholds)
    await _go(cases, thresholds, suite="other-suite")

    first, second, third = (r.run_id for r in rec.requests)
    assert first and first == second
    assert third != first


async def test_commit_sha_unknown_without_env_or_git_L1_POST_5(
    tmp_path, monkeypatch, recorder
):
    cases, thresholds = _setup(tmp_path, monkeypatch, bad=0)
    rec = recorder()
    monkeypatch.setenv("UPSTREAM_EVAL_ADDR", rec.addr)
    monkeypatch.delenv("COMMIT_SHA", raising=False)
    monkeypatch.setenv("GIT_DIR", str(tmp_path / "no-such-git-dir"))
    monkeypatch.chdir(tmp_path)

    await _go(cases, thresholds)

    assert rec.requests[0].commit_sha == "unknown"


@pytest.mark.parametrize("value", ["", None])
async def test_empty_addr_skips_post_with_warning_L1_POST_7(
    value, tmp_path, monkeypatch, capsys
):
    cases, thresholds = _setup(tmp_path, monkeypatch, bad=0)
    if value is None:
        monkeypatch.delenv("UPSTREAM_EVAL_ADDR", raising=False)
    else:
        monkeypatch.setenv("UPSTREAM_EVAL_ADDR", value)
    attempts: list[str] = []

    def spy(*args, **kwargs):
        attempts.append("channel")
        raise AssertionError("connection attempted")

    for name in ("insecure_channel", "secure_channel"):
        monkeypatch.setattr(grpc, name, spy)
        monkeypatch.setattr(grpc.aio, name, spy)

    code = await _go(cases, thresholds)

    assert code == 0
    assert attempts == []
    assert "UPSTREAM_EVAL_ADDR empty" in capsys.readouterr().err
