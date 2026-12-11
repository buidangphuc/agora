import json
from pathlib import Path

from langfuse_setup.bootstrap import run_bootstrap
from tests.conftest import FakeLangfuse
from tests.test_bootstrap import _seed_numeric

FIXTURE = json.loads((Path(__file__).parent / "fixtures" / "evaluator_categorical_4_88_0.json").read_text())
EXCHANGES = FIXTURE["exchanges"]
RECORDED = EXCHANGES["create_categorical"]["request"]["body"]["outputDefinition"]
RECORDED_PATCH = EXCHANGES["patch_numeric_to_categorical"]


class Capturing(FakeLangfuse):
    def __init__(self):
        super().__init__()
        self.bodies = []

    def handle(self, request):
        if request.method in ("POST", "PATCH") and "/evaluators" in request.url.path:
            self.bodies.append((request.method, json.loads(request.content)))
        return super().handle(request)


def test_recorded_categorical_create_is_accepted_and_active():
    exchange = EXCHANGES["create_categorical"]
    assert FIXTURE["langfuse_version"] == "4.88.0"
    assert exchange["response"]["status"] == 201
    assert exchange["response"]["body"]["status"] == "active"
    assert exchange["response"]["body"]["outputDefinition"] == RECORDED
    assert set(RECORDED) == set(FIXTURE["findings"]["categorical_output_definition_keys"])
    assert EXCHANGES["create_categorical_without_multiple_matches_flag"]["response"]["status"] == 400


def test_recorded_patch_changes_data_type_in_place():
    before = EXCHANGES["create_numeric"]["response"]["body"]
    after = RECORDED_PATCH["response"]["body"]
    assert before["outputDefinition"]["dataType"] == "NUMERIC"
    assert RECORDED_PATCH["response"]["status"] == 200
    assert after["id"] == before["id"]
    assert after["version"] == before["version"] + 1
    assert after["outputDefinition"]["dataType"] == "CATEGORICAL"
    assert EXCHANGES["patch_output_definition_only"]["response"]["status"] == 400
    assert EXCHANGES["post_existing_name"]["response"]["body"]["id"] != before["id"]


def test_bootstrap_creates_judges_posts_recorded_output_shape_on_the_wire(settings):
    fake = Capturing()
    run_bootstrap(fake.api(settings), settings)
    posts = [b for m, b in fake.bodies if m == "POST"]
    assert len(posts) == 4
    for body in posts:
        out = body["outputDefinition"]
        assert set(out) == set(RECORDED)
        assert out["dataType"] == RECORDED["dataType"]
        assert out["categories"] == RECORDED["categories"]
        assert out["shouldAllowMultipleMatches"] is False
        assert out["scoreReasoningInstructions"] == RECORDED["scoreReasoningInstructions"]
        assert "minValue" not in out and "maxValue" not in out


def test_numeric_migration_patch_body_on_the_wire_has_recorded_keys_only(settings):
    fake = Capturing()
    _seed_numeric(fake)
    run_bootstrap(fake.api(settings), settings)
    patches = [b for m, b in fake.bodies if m == "PATCH"]
    assert len(patches) == 4
    for body in patches:
        assert set(body) >= set(RECORDED_PATCH["request"]["body"])
        assert body["outputDefinition"]["dataType"] == "CATEGORICAL"
        assert body["outputDefinition"]["categories"] == RECORDED["categories"]
        assert set(body["outputDefinition"]) == set(RECORDED)
        assert "minValue" not in body["outputDefinition"]
        assert "id" not in body and "version" not in body
