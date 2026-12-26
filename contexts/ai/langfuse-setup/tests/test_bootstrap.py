import json

import httpx
import pytest

from langfuse_setup import definitions as d
from langfuse_setup.api import LangfuseApi
from langfuse_setup.bootstrap import run_bootstrap
from langfuse_setup.cli import main
from langfuse_setup.errors import StepError
from tests.conftest import SECRET, FakeLangfuse


def test_first_run_creates_everything(settings):
    fake = FakeLangfuse()
    run_bootstrap(fake.api(settings), settings)
    assert set(fake.connections) == {"llm-fake"}
    assert fake.connections["llm-fake"]["baseURL"] == "http://llm-fake:8099/v1"
    assert fake.connections["llm-fake"]["customModels"] == ["judge"]
    assert sorted(e["name"] for e in fake.evaluators.values()) == sorted(d.EVALUATOR_NAMES)
    assert len(fake.rules) == 4
    for rule in fake.rules.values():
        assert rule["sampling"] == 1.0
        assert {"type": "boolean", "column": "isRootObservation", "operator": "=", "value": True} in rule[
            "filter"
        ]
        assert rule["filter"][0] == {
            "type": "arrayOptions",
            "column": "tags",
            "operator": "any of",
            "value": ["chat", "assistant"],
        }
        assert len(rule["evaluatorAssignments"]) == 1
    assert "chat-mock" in fake.datasets
    assert len(fake.items) == len(d.load_dataset_items())
    chat_prompt = fake.prompts[d.CHAT_PROMPT_NAME][-1]
    assert chat_prompt["type"] == "text"
    assert chat_prompt["labels"] == ["production"]
    assert chat_prompt["prompt"] == d.load_chat_prompt()


def test_second_run_makes_no_write_calls(settings):
    fake = FakeLangfuse()
    run_bootstrap(fake.api(settings), settings)
    fake.write_calls.clear()
    run_bootstrap(fake.api(settings), settings)
    assert fake.write_calls == []


def test_changed_definition_is_updated_not_duplicated(settings):
    fake = FakeLangfuse()
    run_bootstrap(fake.api(settings), settings)
    target = next(e for e in fake.evaluators.values() if e["name"] == "relevance")
    target["prompt"] = [{"role": "user", "content": "changed"}]
    fake.write_calls.clear()
    run_bootstrap(fake.api(settings), settings)
    assert fake.write_calls == [("PATCH", f"/api/public/v2/evaluators/{target['id']}")]
    assert len(fake.evaluators) == 4


def test_unreachable_fails_without_secrets(monkeypatch, capsys):
    monkeypatch.setenv("LANGFUSE_BASE_URL", "http://127.0.0.1:1")
    monkeypatch.setenv("LANGFUSE_PUBLIC_KEY", "pk-lf-public")
    monkeypatch.setenv("LANGFUSE_SECRET_KEY", SECRET)
    code = main(["bootstrap"])
    out = capsys.readouterr()
    text = out.out + out.err
    assert code != 0
    assert "health-check" in text
    assert SECRET not in text
    assert "agora-langfuse-local" not in text


def test_unhealthy_names_step(settings):
    fake = FakeLangfuse(healthy=False)
    with pytest.raises(StepError) as raised:
        run_bootstrap(fake.api(settings), settings)
    assert raised.value.step == "health-check"
    assert fake.write_calls == []


def test_rejected_credentials_name_step_without_secret(settings):
    def handler(request: httpx.Request) -> httpx.Response:
        if request.url.path == "/api/public/health":
            return httpx.Response(200, json={})
        return httpx.Response(401, json={})

    api = LangfuseApi(
        settings.base_url, settings.public_key, settings.secret_key, transport=httpx.MockTransport(handler)
    )
    with pytest.raises(StepError) as raised:
        run_bootstrap(api, settings)
    assert raised.value.step == "auth"
    assert SECRET not in str(raised.value)


def test_paused_evaluator_fails_naming_reason(settings):
    fake = FakeLangfuse()
    run_bootstrap(fake.api(settings), settings)
    target = next(e for e in fake.evaluators.values() if e["name"] == "groundedness")
    target["status"] = "paused"
    target["pausedReason"] = "EVAL_MODEL_CONFIG_INVALID"
    with pytest.raises(StepError) as err:
        run_bootstrap(fake.api(settings), settings)
    assert err.value.step == "evaluators"
    assert "groundedness" in err.value.detail
    assert "EVAL_MODEL_CONFIG_INVALID" in err.value.detail


def test_changed_chat_prompt_gets_a_new_production_version(settings):
    fake = FakeLangfuse()
    run_bootstrap(fake.api(settings), settings)
    fake.prompts[d.CHAT_PROMPT_NAME][-1]["prompt"] = "edited in the UI"
    fake.write_calls.clear()
    run_bootstrap(fake.api(settings), settings)
    assert fake.write_calls == [("POST", "/api/public/v2/prompts")]
    versions = fake.prompts[d.CHAT_PROMPT_NAME]
    assert [v["labels"] for v in versions] == [[], ["production"]]
    assert versions[-1]["prompt"] == d.load_chat_prompt()


def test_chat_prompt_matches_ai_static_prompt():
    import ast

    source = (
        d.ROOT.parents[2] / "contexts/ai/ai" / "app" / "modules" / "ai" / "llm" / "prompt.py"
    ).read_text()
    tree = ast.parse(source)
    static = next(
        node.value
        for node in ast.walk(tree)
        if isinstance(node, ast.AnnAssign) and getattr(node.target, "id", None) == "STATIC_SYSTEM_PROMPT"
    )
    assert d.load_chat_prompt() == ast.literal_eval(static)


NUMERIC = {
    "dataType": "NUMERIC",
    "minValue": 0,
    "maxValue": 1,
    "scoreValueInstructions": "A number between 0 and 1.",
    "scoreReasoningInstructions": "One or two sentences explaining the score.",
}


def _seed_numeric(fake, with_rules=True, extra=None):
    ids = {}
    for index, name in enumerate(d.EVALUATOR_NAMES, start=1):
        old = d.evaluator_definition(name)
        old["outputDefinition"] = dict(NUMERIC)
        evaluator_id = f"clx0eval{index:04d}"
        ids[name] = evaluator_id
        fake.evaluators[evaluator_id] = {**old, "id": evaluator_id, "version": 1}
    rule_ids = {}
    if with_rules:
        for index, name in enumerate(d.EVALUATOR_NAMES, start=1):
            rule = d.rule_definition(name, ids[name])
            rule["filter"] = [
                {"type": "arrayOptions", "column": "tags", "operator": "any of", "value": ["chat"]},
                {"type": "boolean", "column": "isRootObservation", "operator": "=", "value": True},
            ]
            rule_id = f"clx0rule{index:04d}"
            rule_ids[name] = rule_id
            fake.rules[rule_id] = {**rule, "id": rule_id}
    if extra:
        fake.evaluators[extra["id"]] = extra
    return ids, rule_ids


def _snapshot(fake):
    return (
        json.dumps(fake.evaluators, sort_keys=True),
        json.dumps(fake.rules, sort_keys=True),
        json.dumps(fake.items, sort_keys=True),
    )


def test_numeric_evaluators_migrated_in_place_then_idempotent(settings):
    fake = FakeLangfuse()
    ids, rule_ids = _seed_numeric(fake)
    run_bootstrap(fake.api(settings), settings)
    assert set(fake.evaluators) == set(ids.values())
    assert sorted(e["name"] for e in fake.evaluators.values()) == sorted(d.EVALUATOR_NAMES)
    for name, evaluator_id in ids.items():
        evaluator = fake.evaluators[evaluator_id]
        assert evaluator["name"] == name
        assert evaluator["outputDefinition"]["dataType"] == "CATEGORICAL"
        assert evaluator["outputDefinition"]["categories"] == ["pass", "fail"]
        assert evaluator["version"] == 2
    assert set(fake.rules) == set(rule_ids.values())
    for name, rule_id in rule_ids.items():
        rule = fake.rules[rule_id]
        assert rule["filter"][0] == {
            "type": "arrayOptions",
            "column": "tags",
            "operator": "any of",
            "value": ["chat", "assistant"],
        }
        assert {"type": "boolean", "column": "isRootObservation", "operator": "=", "value": True} in rule[
            "filter"
        ]
        assert rule["evaluatorAssignments"] == [{"evaluatorId": ids[name]}]
    after_first = _snapshot(fake)
    fake.write_calls.clear()
    run_bootstrap(fake.api(settings), settings)
    assert fake.write_calls == []
    assert _snapshot(fake) == after_first


def test_migration_sends_no_delete(settings):
    fake = FakeLangfuse()
    custom = {
        "id": "clx0custom001",
        "name": "custom_check",
        "type": "llm_as_judge",
        "version": 3,
        "prompt": [{"role": "user", "content": "check {{input}}"}],
        "outputDefinition": dict(NUMERIC),
    }
    before = json.dumps(custom, sort_keys=True)
    _seed_numeric(fake, extra=custom)
    run_bootstrap(fake.api(settings), settings)
    assert not [c for c in fake.write_calls if c[0] == "DELETE"]
    assert "clx0custom001" in fake.evaluators
    assert json.dumps(fake.evaluators["clx0custom001"], sort_keys=True) == before
    assert not [c for c in fake.write_calls if "clx0custom001" in c[1]]


class RejectingTypeChangeFake(FakeLangfuse):
    def handle(self, request):
        if request.method == "PATCH" and request.url.path.startswith("/api/public/v2/evaluators/"):
            evaluator = self.evaluators[request.url.path.rsplit("/", 1)[1]]
            body = json.loads(request.content)
            if body["outputDefinition"]["dataType"] != evaluator["outputDefinition"]["dataType"]:
                self.write_calls.append((request.method, request.url.path))
                return httpx.Response(400, json={"message": "output data type cannot be changed"})
        if request.method == "POST" and request.url.path == "/api/public/v2/evaluators":
            body = json.loads(request.content)
            existing = next((e for e in self.evaluators.values() if e["name"] == body["name"]), None)
            if existing:
                self.write_calls.append((request.method, request.url.path))
                existing.update(body)
                existing["version"] += 1
                return httpx.Response(201, json=existing)
        return super().handle(request)


def test_numeric_migration_when_patch_rejects_type_change_creates_new_version_never_deletes(settings):
    fake = RejectingTypeChangeFake()
    _ids, rule_ids = _seed_numeric(fake)
    run_bootstrap(fake.api(settings), settings)
    assert not [c for c in fake.write_calls if c[0] == "DELETE"]
    assert sorted(e["name"] for e in fake.evaluators.values()) == sorted(d.EVALUATOR_NAMES)
    for name, rule_id in rule_ids.items():
        rule = fake.rules[rule_id]
        assigned = fake.evaluators[rule["evaluatorAssignments"][0]["evaluatorId"]]
        assert assigned["name"] == name
        assert assigned["outputDefinition"]["dataType"] == "CATEGORICAL"
        assert rule["filter"][0] == {
            "type": "arrayOptions",
            "column": "tags",
            "operator": "any of",
            "value": ["chat", "assistant"],
        }
    fake.write_calls.clear()
    run_bootstrap(fake.api(settings), settings)
    assert fake.write_calls == []


class RejectingCategoricalFake(FakeLangfuse):
    def handle(self, request):
        if request.method in ("POST", "PATCH") and request.url.path.startswith("/api/public/v2/evaluators"):
            body = json.loads(request.content)
            if body.get("outputDefinition", {}).get("dataType") == "CATEGORICAL":
                return httpx.Response(400, json={"message": "unsupported data type"})
        return super().handle(request)


def test_bootstrap_creates_judges_falls_back_to_boolean_when_categorical_rejected(settings):
    fake = RejectingCategoricalFake()
    run_bootstrap(fake.api(settings), settings)
    assert sorted(e["name"] for e in fake.evaluators.values()) == sorted(d.EVALUATOR_NAMES)
    for evaluator in fake.evaluators.values():
        assert evaluator["outputDefinition"]["dataType"] == "BOOLEAN"
        assert "categories" not in evaluator["outputDefinition"]
        assert evaluator["outputDefinition"]["scoreReasoningInstructions"]
    assert len(fake.rules) == 4
    fake.write_calls.clear()
    run_bootstrap(fake.api(settings), settings)
    assert [c for c in fake.write_calls if "/evaluators" in c[1]] == []


def test_the_command_exits_0_twice_and_leaves_the_same_definitions(settings, monkeypatch):
    fake = FakeLangfuse()
    monkeypatch.setattr("langfuse_setup.cli.load_settings", lambda need_gateway: settings)
    monkeypatch.setattr("langfuse_setup.cli.LangfuseApi", lambda *_: fake.api(settings))
    assert main(["bootstrap"]) == 0
    after_first = _snapshot(fake)
    assert (len(fake.evaluators), len(fake.rules), len(fake.items)) == (4, 4, len(d.load_dataset_items()))
    assert main(["bootstrap"]) == 0
    assert _snapshot(fake) == after_first
