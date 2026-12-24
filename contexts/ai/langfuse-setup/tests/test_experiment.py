import json
from datetime import UTC, datetime
from pathlib import Path
from types import SimpleNamespace

import httpx
import pytest

from langfuse_setup import definitions as d
from langfuse_setup.errors import StepError
from langfuse_setup.experiment import collect_scores, request_id, run_experiment, summarize
from tests.conftest import FakeLangfuse

SCORE_ROWS = json.loads((Path(__file__).parent / "fixtures" / "score_rows_v3.json").read_text())


class FakeGateway:
    def __init__(self):
        self.calls = []
        self.request_ids = []

    def client(self):
        return httpx.Client(base_url="http://gateway.test", transport=httpx.MockTransport(self.handle))

    def handle(self, request: httpx.Request) -> httpx.Response:
        self.calls.append(request.url.path)
        if request.url.path.endswith("/Register"):
            return httpx.Response(200, json={"result": {"token": "tkn"}})
        self.request_ids.append(request.headers["x-request-id"])
        payload = json.dumps({"delta": "xin chao"}).encode()
        raw = b"\x00" + len(payload).to_bytes(4, "big") + payload
        return httpx.Response(200, headers={"content-type": "application/connect+json"}, content=raw)


class FakeDataset:
    def __init__(self, fake: FakeLangfuse, fail_items: int = 0, verdicts=None):
        self.fake = fake
        self.verdicts = verdicts or {}
        self.fail_items = fail_items
        self.items = [SimpleNamespace(id=i["id"], input=i["input"]) for i in d.load_dataset_items()]
        self.run_kwargs = None

    def run_experiment(self, *, name, run_name, task, max_concurrency):
        self.run_kwargs = {"name": name, "run_name": run_name}
        results = []
        for n, item in enumerate(self.items):
            if n < self.fail_items:
                continue
            output = task(item=item)
            trace_id = f"t{n}"
            for score_name in d.EVALUATOR_NAMES:
                self.fake.scores.append(
                    {
                        "name": score_name,
                        "value": self.verdicts.get(score_name, lambda n: "pass")(n),
                        "dataType": "CATEGORICAL",
                        "subject": {"kind": "observation", "id": f"o{n}", "traceId": trace_id},
                    }
                )
            results.append(SimpleNamespace(trace_id=trace_id, output=output))
        return SimpleNamespace(item_results=results)


class FakeSdk:
    def __init__(self, dataset):
        self.dataset = dataset
        self.flushed = False

    def get_dataset(self, name):
        assert name == "chat-mock"
        return self.dataset

    def flush(self):
        self.flushed = True


def test_duplicate_run_name_refused(settings):
    fake = FakeLangfuse()
    fake.experiments.append({"name": "dup"})
    gateway = FakeGateway()
    sdk = FakeSdk(FakeDataset(fake))
    with pytest.raises(StepError) as raised:
        run_experiment(fake.api(settings), sdk, gateway.client(), "dup", sleep=lambda s: None)
    assert raised.value.step == "run-check"
    assert gateway.calls == []
    assert sdk.dataset.run_kwargs is None
    assert fake.write_calls == []


def test_full_run_summarises_scores(settings):
    fake = FakeLangfuse()
    gateway = FakeGateway()
    sdk = FakeSdk(FakeDataset(fake))
    summary = run_experiment(fake.api(settings), sdk, gateway.client(), "r1", sleep=lambda s: None)
    count = len(d.load_dataset_items())
    assert summary == {
        "run_name": "r1",
        "items": count,
        "pass_rates": {name: 1.0 for name in d.EVALUATOR_NAMES},
    }
    assert sdk.dataset.run_kwargs == {"name": "r1", "run_name": "r1"}
    assert sdk.flushed
    assert gateway.request_ids == [request_id("r1", i["id"]) for i in d.load_dataset_items()]
    assert gateway.request_ids[0] == "exp-r1-chat-mock-01"


def test_failed_items_fail_the_run(settings):
    fake = FakeLangfuse()
    sdk = FakeSdk(FakeDataset(fake, fail_items=1))
    with pytest.raises(StepError) as raised:
        run_experiment(fake.api(settings), sdk, FakeGateway().client(), "r2", sleep=lambda s: None)
    assert raised.value.step == "experiment"


def test_missing_scores_time_out(settings):
    fake = FakeLangfuse()
    sdk = FakeSdk(FakeDataset(fake))
    original = sdk.dataset.run_experiment

    def without_scores(**kwargs):
        result = original(**kwargs)
        fake.scores.clear()
        return result

    sdk.dataset.run_experiment = without_scores
    with pytest.raises(StepError) as raised:
        run_experiment(
            fake.api(settings), sdk, FakeGateway().client(), "r3", sleep=lambda s: None, score_wait=0
        )
    assert raised.value.step == "scores"


def test_invalid_run_name_refused_before_any_call(settings):
    fake = FakeLangfuse()
    gateway = FakeGateway()
    with pytest.raises(StepError):
        run_experiment(fake.api(settings), FakeSdk(FakeDataset(fake)), gateway.client(), "bad name!")
    assert gateway.calls == []


def test_pass_rate_counts_pass_verdicts_summary(settings):
    scores = {f"t{n}": {name: ("fail" if n == 3 else "pass") for name in d.EVALUATOR_NAMES} for n in range(4)}
    summary = summarize(4, scores)
    assert summary["items"] == 4
    assert summary["pass_rates"]["relevance"] == 0.75
    assert "means" not in summary


def test_pass_rate_counts_pass_verdicts(settings):
    fake = FakeLangfuse()
    count = len(d.load_dataset_items())
    sdk = FakeSdk(
        FakeDataset(
            fake,
            verdicts={"relevance": lambda n: "fail" if n % 4 == 3 else "pass"},
        )
    )
    summary = run_experiment(fake.api(settings), sdk, FakeGateway().client(), "r4", sleep=lambda s: None)
    expected = round(sum(1 for n in range(count) if n % 4 != 3) / count, 4)
    assert summary["pass_rates"]["relevance"] == expected
    for name in d.EVALUATOR_NAMES:
        if name != "relevance":
            assert summary["pass_rates"][name] == 1.0
        assert 0 <= summary["pass_rates"][name] <= 1
    assert "means" not in summary


def test_pass_rate_ignores_numeric_legacy_scores(settings):
    fake = FakeLangfuse()
    sdk = FakeSdk(FakeDataset(fake, verdicts={"relevance": lambda n: 0.8}))
    with pytest.raises(StepError) as raised:
        run_experiment(
            fake.api(settings), sdk, FakeGateway().client(), "r5", sleep=lambda s: None, score_wait=0
        )
    assert raised.value.step == "scores"


def collected(fake, settings, row, **changes):
    waits = []
    for name in d.EVALUATOR_NAMES:
        fake.scores.append({**row, **changes, "name": name})
    trace_id = row["subject"]["traceId"]
    clock = iter(range(100))
    since = datetime(2026, 12, 24, tzinfo=UTC)
    scores = collect_scores(fake.api(settings), {trace_id}, since, 50, waits.append, lambda: next(clock))
    return scores.get(trace_id, {}), waits


@pytest.mark.parametrize(
    ("kind", "changes", "verdict"),
    [
        ("categorical", {}, "pass"),
        ("categorical", {"value": 1, "stringValue": "fail"}, "fail"),
        ("boolean", {}, "fail"),
        ("boolean", {"value": True}, "pass"),
    ],
)
def test_a_verdict_is_read_without_waiting(settings, kind, changes, verdict):
    scores, waits = collected(FakeLangfuse(), settings, SCORE_ROWS[kind], **changes)
    assert scores == dict.fromkeys(d.EVALUATOR_NAMES, verdict)
    assert waits == []


def test_a_numeric_score_is_not_a_verdict(settings):
    scores, waits = collected(
        FakeLangfuse(), settings, SCORE_ROWS["categorical"], value=1, dataType="NUMERIC"
    )
    assert scores == {}
    assert waits
