import json
from concurrent import futures
from types import SimpleNamespace

import pytest

from langfuse_setup import experiment as legacy
from langfuse_setup.assistant_experiment import run_assistant_experiment
from langfuse_setup.cli import main
from langfuse_setup.errors import StepError
from langfuse_setup.team_ai import team_ai_caller
from tests.conftest import SECRET, FakeLangfuse
from tests.test_experiment import FakeDataset, FakeGateway, FakeSdk

DATASET = "assistant-price-one_match"
JUDGES = ("relevance", "groundedness", "safety_scope", "language_tone")


class FakeRpcError(Exception):
    def __init__(self, name):
        super().__init__(name)
        self._name = name

    def code(self):
        return SimpleNamespace(name=self._name)


class Clock:
    def __init__(self):
        self.now = 0.0

    def __call__(self):
        return self.now

    def sleep(self, seconds):
        self.now += seconds


class FakeAssistant:
    def __init__(self, error=None):
        self.error = error
        self.calls = []

    def __call__(self, message, user_id):
        self.calls.append({"message": message, "user_id": user_id})
        if self.error:
            raise self.error
        return SimpleNamespace(request_id=f"{len(self.calls):032x}")


class FakeTraces:
    def __init__(self, missing=False):
        self.missing = missing
        self.tags = {}
        self.metadata = {}

    def find(self, request_id):
        if self.missing:
            return None
        return f"trace-{request_id}"

    def patch(self, trace_id, *, add_tags, metadata):
        self.tags.setdefault(trace_id, ["assistant", "synthetic", "feature:price"])
        for tag in add_tags:
            if tag not in self.tags[trace_id]:
                self.tags[trace_id].append(tag)
        self.metadata.setdefault(trace_id, {}).update(metadata)


class StoreSdk:
    def __init__(self, fake):
        self.fake = fake
        self.requested = []

    def get_dataset(self, name):
        self.requested.append(name)
        rows = [i for i in self.fake.items.values() if i.get("datasetName") == name]
        items = [
            SimpleNamespace(
                id=i["id"],
                input=i["input"],
                expected_output=i.get("expectedOutput"),
                metadata=i.get("metadata") or {},
            )
            for i in rows
        ]
        return SimpleNamespace(items=items)


def put_items(fake, count, name=DATASET, source="synthetic"):
    for n in range(count):
        fake.items[f"item-{n}"] = {
            "id": f"item-{n}",
            "datasetName": name,
            "input": f"cau hoi so {n}",
            "metadata": {"source": source, "feature": "price", "scenario": "one_match"},
        }


def add_scores(fake, traces_for, rel_fail=0, skip=0):
    for n, trace_id in enumerate(traces_for):
        if n >= len(traces_for) - skip:
            continue
        for name in JUDGES:
            verdict = "fail" if name == "relevance" and n < rel_fail else "pass"
            fake.scores.append(
                {
                    "name": name,
                    "value": verdict,
                    "dataType": "CATEGORICAL",
                    "subject": {"kind": "observation", "id": f"o{n}", "traceId": trace_id},
                }
            )


def trace_ids(count):
    return [f"trace-{n + 1:032x}" for n in range(count)]


def run(fake, settings, assistant, traces, clock=None, dataset=DATASET, root=None, **kwargs):
    clock = clock or Clock()
    return run_assistant_experiment(
        api=fake.api(settings),
        client=StoreSdk(fake),
        call_assistant=assistant,
        traces=traces,
        dataset=dataset,
        run_name="run-1",
        root=root,
        sleep=clock.sleep,
        clock=clock,
        **kwargs,
    )


@pytest.fixture
def no_buyer(monkeypatch):
    def boom(*args, **kwargs):
        raise AssertionError("buyer registration must not happen for assistant datasets")

    monkeypatch.setattr(legacy, "register_buyer", boom)


def test_unreachable_team_ai_stops_without_buyer_fallback(settings, no_buyer):
    fake = FakeLangfuse()
    put_items(fake, 3)
    assistant = FakeAssistant(error=FakeRpcError("UNAVAILABLE"))
    with pytest.raises(StepError) as raised:
        run(fake, settings, assistant, FakeTraces())
    assert raised.value.step == "team-ai"
    assert len(assistant.calls) == 1
    assert not any("/Register" in p for _, p in fake.write_calls)


def test_unreachable_team_ai_deadline_exceeded_stops(settings, no_buyer):
    fake = FakeLangfuse()
    put_items(fake, 3)
    with pytest.raises(StepError) as raised:
        run(fake, settings, FakeAssistant(error=FakeRpcError("DEADLINE_EXCEEDED")), FakeTraces())
    assert raised.value.step == "team-ai"


def test_unreachable_team_ai_unset_address_exit_1_at_team_ai(monkeypatch, capsys):
    monkeypatch.setenv("LANGFUSE_BASE_URL", "http://127.0.0.1:9")
    monkeypatch.setenv("LANGFUSE_PUBLIC_KEY", "pk-lf-public")
    monkeypatch.setenv("LANGFUSE_SECRET_KEY", SECRET)
    monkeypatch.delenv("GATEWAY_URL", raising=False)
    monkeypatch.delenv("TEAM_AI_GRPC_ADDR", raising=False)
    code = main(["experiment", "--dataset", DATASET, "--run-name", "run-1"])
    err = capsys.readouterr().err
    assert code == 1
    assert "'team-ai'" in err
    assert SECRET not in err


@pytest.mark.parametrize("status", ["PERMISSION_DENIED", "UNAUTHENTICATED"])
def test_denied_principal_reports_status_only(settings, no_buyer, status):
    fake = FakeLangfuse()
    put_items(fake, 3)
    assistant = FakeAssistant(error=FakeRpcError(status))
    with pytest.raises(StepError) as raised:
        run(fake, settings, assistant, FakeTraces())
    assert raised.value.step == "team-ai-auth"
    assert status in raised.value.detail
    assert len(assistant.calls) == 1


@pytest.mark.parametrize(
    "dataset",
    [
        "assistant-bogus-one_match",
        "assistant-price-nope",
        "assistant-price",
        "assistant-",
        "assistant-price-one_match-extra",
    ],
)
def test_unknown_or_empty_dataset_rejected(settings, dataset):
    fake = FakeLangfuse()
    put_items(fake, 3, name=dataset)
    assistant = FakeAssistant()
    with pytest.raises(StepError) as raised:
        run(fake, settings, assistant, FakeTraces(), dataset=dataset)
    assert raised.value.step == "dataset"
    assert assistant.calls == []


def test_unknown_or_empty_dataset_rejected_when_zero_items(settings):
    fake = FakeLangfuse()
    assistant = FakeAssistant()
    with pytest.raises(StepError) as raised:
        run(fake, settings, assistant, FakeTraces())
    assert raised.value.step == "dataset"
    assert assistant.calls == []


def test_chat_mock_path_unchanged(settings):
    fake = FakeLangfuse()
    gateway = FakeGateway()
    sdk = FakeSdk(FakeDataset(fake))
    summary = legacy.run_experiment(
        fake.api(settings), sdk, gateway.client(), "chat-run", sleep=lambda s: None
    )
    assert any(p.endswith("/Register") for p in gateway.calls)
    assert any(p.endswith("/StreamChat") for p in gateway.calls)
    assert summary["items"] == len(sdk.dataset.items)


def test_missing_langfuse_keys_exit_1_without_printing_keys(monkeypatch, capsys):
    monkeypatch.setenv("LANGFUSE_BASE_URL", "http://127.0.0.1:9")
    monkeypatch.delenv("LANGFUSE_PUBLIC_KEY", raising=False)
    monkeypatch.setenv("LANGFUSE_SECRET_KEY", SECRET)
    monkeypatch.delenv("GATEWAY_URL", raising=False)
    monkeypatch.setenv("TEAM_AI_GRPC_ADDR", "127.0.0.1:1")
    code = main(["experiment", "--dataset", DATASET, "--run-name", "run-1"])
    err = capsys.readouterr().err
    assert code == 1
    assert "'langfuse-config'" in err
    assert "'team-ai'" not in err
    assert SECRET not in err


def test_missing_langfuse_secret_key_exit_1_at_langfuse_config(monkeypatch, capsys):
    monkeypatch.setenv("LANGFUSE_BASE_URL", "http://127.0.0.1:9")
    monkeypatch.setenv("LANGFUSE_PUBLIC_KEY", "pk-lf-public")
    monkeypatch.delenv("LANGFUSE_SECRET_KEY", raising=False)
    monkeypatch.delenv("GATEWAY_URL", raising=False)
    monkeypatch.setenv("TEAM_AI_GRPC_ADDR", "127.0.0.1:1")
    code = main(["experiment", "--dataset", DATASET, "--run-name", "run-1"])
    err = capsys.readouterr().err
    assert code == 1
    assert "'langfuse-config'" in err
    assert "pk-lf-public" not in err


def test_trace_not_found_exits_1_at_trace_lookup(settings):
    fake = FakeLangfuse()
    put_items(fake, 2)
    clock = Clock()
    with pytest.raises(StepError) as raised:
        run(fake, settings, FakeAssistant(), FakeTraces(missing=True), clock=clock, trace_timeout=10)
    assert raised.value.step == "trace-lookup"
    assert "item-0" in raised.value.detail
    assert "cau hoi so" not in raised.value.detail
    assert clock.now <= 15


def test_gold_verdict_copied_from_item(settings, tmp_path):
    gold_dir = tmp_path / "datasets" / "gold"
    gold_dir.mkdir(parents=True)
    line = {
        "input": "gia loa bao nhieu",
        "expected_output": {"verdict": "fail", "criterion": "groundedness"},
        "metadata": {"feature": "price", "scenario": "one_match"},
    }
    (gold_dir / "price.jsonl").write_text(json.dumps(line) + "\n")
    fake = FakeLangfuse()
    fake.items["gen-1"] = {
        "id": "gen-1",
        "datasetName": DATASET,
        "input": "cau hoi sinh ra",
        "metadata": {"source": "synthetic", "feature": "price", "scenario": "one_match"},
    }
    assistant = FakeAssistant()
    traces = FakeTraces()
    ids = trace_ids(2)
    add_scores(fake, ids)
    run(fake, settings, assistant, traces, root=tmp_path)

    gold = [i for i in fake.items.values() if (i.get("metadata") or {}).get("source") == "gold"]
    assert len(gold) == 1
    assert gold[0]["datasetName"] == DATASET
    assert gold[0]["expectedOutput"]["verdict"] == "fail"
    gold_message = gold[0]["input"]
    assert gold_message == "gia loa bao nhieu"

    sent = {c["message"]: n for n, c in enumerate(assistant.calls, start=1)}
    assert set(sent) == {"gia loa bao nhieu", "cau hoi sinh ra"}
    gold_trace = f"trace-{sent[gold_message]:032x}"
    synth_trace = f"trace-{sent['cau hoi sinh ra']:032x}"
    assert traces.metadata[gold_trace]["gold_verdict"] == "fail"
    assert traces.metadata[gold_trace]["gold_criterion"] == "groundedness"
    assert gold[0]["expectedOutput"]["criterion"] == "groundedness"
    assert "gold_verdict" not in traces.metadata.get(synth_trace, {})
    assert "gold_criterion" not in traces.metadata.get(synth_trace, {})
    assert "scenario:one_match" in traces.tags[gold_trace]
    assert "scenario:one_match" in traces.tags[synth_trace]
    assert {"assistant", "synthetic", "feature:price"} <= set(traces.tags[synth_trace])
    assert all(c["user_id"] == "" for c in assistant.calls)


@pytest.mark.parametrize("expected", [{"verdict": "fail"}, {"verdict": "fail", "criterion": "tone"}])
def test_gold_line_without_known_criterion_fails_gold_step(settings, tmp_path, expected):
    gold_dir = tmp_path / "datasets" / "gold"
    gold_dir.mkdir(parents=True)
    line = {
        "input": "gia loa bao nhieu",
        "expected_output": expected,
        "metadata": {"feature": "price", "scenario": "one_match"},
    }
    (gold_dir / "price.jsonl").write_text(json.dumps(line) + "\n")
    fake = FakeLangfuse()
    assistant = FakeAssistant()
    with pytest.raises(StepError) as raised:
        run(fake, settings, assistant, FakeTraces(), root=tmp_path)
    assert raised.value.step == "gold"
    assert "criterion" in raised.value.detail
    assert "gia loa" not in raised.value.detail
    assert not [i for i in fake.items.values() if (i.get("metadata") or {}).get("source") == "gold"]
    assert assistant.calls == []


def test_gold_upsert_is_idempotent_with_stable_id(settings, tmp_path):
    gold_dir = tmp_path / "datasets" / "gold"
    gold_dir.mkdir(parents=True)
    line = {
        "input": "gia loa bao nhieu",
        "expected_output": {"verdict": "pass", "criterion": "relevance"},
        "metadata": {"feature": "price", "scenario": "one_match"},
    }
    other = {**line, "metadata": {"feature": "stock", "scenario": "one_match"}}
    (gold_dir / "mixed.jsonl").write_text(json.dumps(line) + "\n" + json.dumps(other) + "\n")
    fake = FakeLangfuse()
    for _ in range(2):
        add_scores(fake, trace_ids(1))
        run(fake, settings, FakeAssistant(), FakeTraces(), root=tmp_path)
    gold = [i for i in fake.items.values() if (i.get("metadata") or {}).get("source") == "gold"]
    assert len(gold) == 1
    assert gold[0]["metadata"]["feature"] == "price"


def test_pass_rates_from_binary_verdicts(settings):
    fake = FakeLangfuse()
    put_items(fake, 50)
    add_scores(fake, trace_ids(50), rel_fail=5)
    summary = run(fake, settings, FakeAssistant(), FakeTraces())
    assert summary["items"] == 50
    assert summary["unjudged"] == 0
    assert summary["pass_rates"]["relevance"] == pytest.approx(0.9)
    assert summary["pass_rates"]["groundedness"] == pytest.approx(1.0)
    assert set(summary["pass_rates"]) == set(JUDGES)


def test_judge_timeout_reports_unjudged(settings):
    fake = FakeLangfuse()
    put_items(fake, 50)
    add_scores(fake, trace_ids(50), rel_fail=7, skip=3)
    clock = Clock()
    with pytest.raises(StepError) as raised:
        run(fake, settings, FakeAssistant(), FakeTraces(), clock=clock, judge_timeout=600)
    assert raised.value.step == "judge-wait"
    summary = raised.value.summary
    assert summary["items"] == 50
    assert summary["unjudged"] == 3
    assert summary["pass_rates"]["relevance"] == pytest.approx(40 / 47, abs=1e-4)
    assert clock.now <= 600 + 30


def test_the_runner_image_installs_grpc_for_the_team_ai_caller():
    """team_ai_caller imports grpc, so the locked runtime dependencies must include it."""
    import tomllib
    from pathlib import Path

    root = Path(__file__).resolve().parents[1]
    lock = tomllib.loads((root / "uv.lock").read_text())
    project = next(p for p in lock["package"] if p["name"] == "platform-langfuse")
    names = [d["name"] for d in project["dependencies"]]
    assert "grpcio" in names, names
    dockerfile = (root / "Dockerfile").read_text()
    assert "COPY pyproject.toml uv.lock" in dockerfile
    assert "uv sync --frozen" in dockerfile


def test_runner_calls_team_ai_as_the_synthetic_service_principal():
    import grpc

    seen = []

    def reply(request, context):
        seen.append(dict(context.invocation_metadata()))
        return b'"\x03req'

    server = grpc.server(futures.ThreadPoolExecutor(max_workers=1))
    handler = grpc.unary_unary_rpc_method_handler(reply)
    server.add_generic_rpc_handlers(
        [grpc.method_handlers_generic_handler("platform.ai.v1.AIService", {"ShoppingAssistant": handler})]
    )
    port = server.add_insecure_port("127.0.0.1:0")
    server.start()
    try:
        response = team_ai_caller(f"127.0.0.1:{port}")("cau hoi", "")
    finally:
        server.stop(None)
    assert response.request_id == "req"
    assert seen[0]["x-principal-id"] == "service-eval-synth"
    assert seen[0]["x-principal-type"] == "service"
