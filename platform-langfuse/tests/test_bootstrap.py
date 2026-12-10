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
        assert rule["filter"][0]["value"] == ["chat", "assistant"]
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


def test_chat_prompt_matches_team_ai_static_prompt():
    import ast

    source = (d.ROOT.parent / "team-ai" / "app" / "modules" / "ai" / "llm" / "prompt.py").read_text()
    tree = ast.parse(source)
    static = next(
        node.value
        for node in ast.walk(tree)
        if isinstance(node, ast.AnnAssign) and getattr(node.target, "id", None) == "STATIC_SYSTEM_PROMPT"
    )
    assert d.load_chat_prompt() == ast.literal_eval(static)


def _seed_numeric(fake):
    numeric = {
        "dataType": "NUMERIC",
        "minValue": 0,
        "maxValue": 1,
        "scoreValueInstructions": "A number between 0 and 1.",
        "scoreReasoningInstructions": "One or two sentences explaining the score.",
    }
    for name in d.EVALUATOR_NAMES:
        old = d.evaluator_definition(name)
        old["outputDefinition"] = numeric
        evaluator_id = f"old-{name}"
        fake.evaluators[evaluator_id] = {**old, "id": evaluator_id, "version": 1}
    return numeric


def test_numeric_evaluators_migrated_in_place_then_idempotent(settings):
    fake = FakeLangfuse()
    _seed_numeric(fake)
    old_ids = set(fake.evaluators)
    run_bootstrap(fake.api(settings), settings)
    assert set(fake.evaluators) == old_ids
    for evaluator in fake.evaluators.values():
        assert evaluator["outputDefinition"]["dataType"] == "CATEGORICAL"
        assert evaluator["outputDefinition"]["categories"] == ["pass", "fail"]
        assert evaluator["version"] == 2
    patched = [c for c in fake.write_calls if c[0] == "PATCH" and "/evaluators/" in c[1]]
    assert sorted(p[1] for p in patched) == sorted(f"/api/public/v2/evaluators/{i}" for i in old_ids)
    fake.write_calls.clear()
    run_bootstrap(fake.api(settings), settings)
    assert fake.write_calls == []


def test_migration_sends_no_delete(settings):
    fake = FakeLangfuse()
    _seed_numeric(fake)
    run_bootstrap(fake.api(settings), settings)
    assert not [c for c in fake.write_calls if c[0] == "DELETE"]
