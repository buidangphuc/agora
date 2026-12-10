import json
from pathlib import Path

from langfuse_setup.bootstrap import run_bootstrap
from tests.conftest import FakeLangfuse
from tests.test_bootstrap import _seed_numeric

FIXTURE = json.loads((Path(__file__).parent / "fixtures" / "evaluator_categorical_4_88_0.json").read_text())
RECORDED = FIXTURE["create_request"]["body"]["outputDefinition"]


class Capturing(FakeLangfuse):
    def __init__(self):
        super().__init__()
        self.bodies = []

    def handle(self, request):
        if request.method in ("POST", "PATCH") and "/evaluators" in request.url.path:
            self.bodies.append((request.method, json.loads(request.content)))
        return super().handle(request)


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
        assert out["scoreReasoningInstructions"] == RECORDED["scoreReasoningInstructions"]
        assert "minValue" not in out and "maxValue" not in out


def test_numeric_migration_patch_body_on_the_wire_has_recorded_keys_only(settings):
    fake = Capturing()
    _seed_numeric(fake)
    run_bootstrap(fake.api(settings), settings)
    patches = [b for m, b in fake.bodies if m == "PATCH"]
    assert len(patches) == 4
    for body in patches:
        assert set(body) >= set(FIXTURE["patch_request"]["body_keys"])
        assert body["outputDefinition"]["dataType"] == "CATEGORICAL"
        assert body["outputDefinition"]["categories"] == RECORDED["categories"]
        assert "minValue" not in body["outputDefinition"]
        assert "id" not in body and "name" not in body and "version" not in body
