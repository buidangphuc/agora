import httpx
import pytest

from langfuse_setup import definitions as d
from langfuse_setup.bootstrap import run_bootstrap
from langfuse_setup.errors import StepError
from tests.conftest import FakeLangfuse

EVALUATORS = "/api/public/v2/evaluators"


class RefusingEvaluatorWrites(FakeLangfuse):
    def __init__(self, status):
        super().__init__()
        self.status = status

    def handle(self, request):
        if self.status and request.method != "GET" and request.url.path.startswith(EVALUATORS):
            self.write_calls.append((request.method, request.url.path))
            return httpx.Response(self.status, json={"message": "refused"})
        return super().handle(request)


def evaluator_writes(fake):
    return [method for method, path in fake.write_calls if path.startswith(EVALUATORS)]


@pytest.mark.parametrize(
    ("status", "writes"),
    [
        pytest.param(500, ["POST"], id="a server fault sends no second definition"),
        pytest.param(400, ["POST", "POST"], id="both definitions are refused"),
    ],
)
def test_a_new_evaluator_falls_back_only_after_a_400(settings, status, writes):
    fake = RefusingEvaluatorWrites(status)
    with pytest.raises(StepError) as raised:
        run_bootstrap(fake.api(settings), settings)
    assert raised.value.step == "evaluators"
    assert evaluator_writes(fake) == writes


@pytest.mark.parametrize("status", [500, 403])
def test_a_failed_evaluator_update_never_creates_a_second_one(settings, status):
    fake = RefusingEvaluatorWrites(None)
    run_bootstrap(fake.api(settings), settings)
    next(iter(fake.evaluators.values()))["prompt"] = [{"role": "user", "content": "changed"}]
    fake.write_calls.clear()
    fake.status = status
    with pytest.raises(StepError) as raised:
        run_bootstrap(fake.api(settings), settings)
    assert raised.value.step == "evaluators"
    assert evaluator_writes(fake) == ["PATCH"]


@pytest.fixture
def bootstrapped(settings):
    fake = FakeLangfuse()
    run_bootstrap(fake.api(settings), settings)
    fake.write_calls.clear()
    return fake


def test_a_changed_connection_is_repaired_with_one_write(settings, bootstrapped):
    connection = bootstrapped.connections[d.CONNECTION_NAME]
    connection["baseURL"] = "http://elsewhere.test/v1"
    run_bootstrap(bootstrapped.api(settings), settings)
    assert bootstrapped.write_calls == [("PUT", "/api/public/llm-connections")]
    assert bootstrapped.connections[d.CONNECTION_NAME]["baseURL"] == settings.llm_base_url


def test_the_order_of_the_connection_models_is_no_change(settings, bootstrapped, monkeypatch):
    desired = {**d.connection_definition(settings), "customModels": ["judge", "chat"]}
    monkeypatch.setattr(d, "connection_definition", lambda _: desired)
    bootstrapped.connections[d.CONNECTION_NAME]["customModels"] = ["chat", "judge"]
    run_bootstrap(bootstrapped.api(settings), settings)
    assert bootstrapped.write_calls == []


def test_a_changed_dataset_item_is_repaired_with_one_write(settings, bootstrapped):
    item = next(iter(bootstrapped.items.values()))
    expected = item["expectedOutput"]
    bootstrapped.items[item["id"]] = {**item, "expectedOutput": "edited in the UI"}
    run_bootstrap(bootstrapped.api(settings), settings)
    assert bootstrapped.write_calls == [("POST", "/api/public/dataset-items")]
    assert bootstrapped.items[item["id"]]["expectedOutput"] == expected


def test_a_disabled_rule_is_enabled_with_one_write(settings, bootstrapped):
    rule = next(iter(bootstrapped.rules.values()))
    rule["enabled"] = False
    run_bootstrap(bootstrapped.api(settings), settings)
    assert bootstrapped.write_calls == [("PATCH", f"/api/public/v2/evaluation-rules/{rule['id']}")]
    assert bootstrapped.rules[rule["id"]]["enabled"] is True
