from __future__ import annotations

import json
from argparse import Namespace
from collections import Counter
from concurrent import futures
from pathlib import Path

import grpc
import pytest

from app.transport.grpc._pb.platform.eval.v1 import eval_pb2, eval_pb2_grpc
from scripts.run_eval import FEATURES, _run
from tests.factories import build_test_settings

CASES = Path(__file__).resolve().parents[2] / "evals" / "assistant_l1.jsonl"


class _Recorder(eval_pb2_grpc.EvalAdminServiceServicer):
    def __init__(self) -> None:
        self.requests: list[eval_pb2.RecordEvalRunRequest] = []

    def RecordEvalRun(self, request, context):
        self.requests.append(request)
        return eval_pb2.RecordEvalRunResponse()


@pytest.fixture
def recorder(monkeypatch):
    servicer = _Recorder()
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=2))
    eval_pb2_grpc.add_EvalAdminServiceServicer_to_server(servicer, server)
    port = server.add_insecure_port("127.0.0.1:0")
    server.start()
    monkeypatch.setenv("UPSTREAM_EVAL_ADDR", f"127.0.0.1:{port}")
    yield servicer
    server.stop(0)


async def test_shipped_cases_post_every_feature_with_the_printed_counters(
    recorder, capsys
):
    code = await _run(
        Namespace(cases=str(CASES), min_score=0.0, thresholds=None, suite=None),
        settings=build_test_settings(),
    )
    printed = json.loads(capsys.readouterr().out)

    assert code == 0
    [request] = recorder.requests
    assert request.suite == "assistant_l1"
    posted = {r.feature: (r.passed, r.total) for r in request.results}
    assert len(request.results) == len(FEATURES) == 5
    assert set(posted) == set(FEATURES)
    assert posted == {
        name: (body["passed"], body["scored"])
        for name, body in printed["features"].items()
    }
    shipped = Counter(
        json.loads(line)["metadata"]["feature"]
        for line in CASES.read_text().splitlines()
        if line.strip()
    )
    assert all(posted[name][1] >= shipped[name] > 0 for name in FEATURES)
    assert sum(total for _, total in posted.values()) == printed["scored"]
