import json
import re
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[4]
FINETUNE = "contexts/ai/finetune"
SERVING_HALF = (
    "src/datascience/serve",
    "src/datascience/package.py",
    "src/datascience/optimize.py",
    "src/datascience/serve_analyzer.py",
    "config/serving.yaml",
    "ops/serve-cpu",
)
SERVING_TOKENS = (
    "serve/local",
    "serve.local",
    "datascience/package",
    "datascience.package",
    "datascience/optimize",
    "datascience.optimize",
    "serve_analyzer",
    "serve/triton",
    "serve.triton",
    "deploy_sagemaker",
    "serve-cpu",
)


def _git(*args):
    out = subprocess.run(["git", *args], cwd=ROOT, capture_output=True, text=True, check=True)
    return out.stdout.strip()


def test_history_kept_and_local_stack_dropped():
    imported = _git("log", "--format=%H", "--grep=^git-subtree-dir: platform-finetune$", "-n", "1")
    assert imported
    parents = _git("rev-list", "--parents", "-n", "1", imported).split()
    assert len(parents) == 3
    assert int(_git("rev-list", "--count", parents[2])) > 1
    assert _git("ls-files", FINETUNE)
    assert _git("ls-files", f"{FINETUNE}/ops/docker-compose.yml") == ""
    assert not (ROOT / FINETUNE / "ops/docker-compose.yml").exists()


def test_no_serving_file_or_manifest_reference_remains():
    assert _git("ls-files", *(f"{FINETUNE}/{path}" for path in SERVING_HALF)) == ""

    manifests = sorted((ROOT / "infra/gitops").rglob("*.yaml"))
    assert any("finetune" in str(path) for path in manifests)
    hits = [
        f"{path.relative_to(ROOT)}: {token}"
        for path in (ROOT / "infra/compose/services.yaml", *manifests)
        for token in SERVING_TOKENS
        if token in path.read_text("utf-8")
    ]
    assert hits == []


def test_artifacts_untracked():
    assert _git("ls-files", f"{FINETUNE}/artifacts") == ""
    assert _git("check-ignore", f"{FINETUNE}/artifacts/registry/x") == f"{FINETUNE}/artifacts/registry/x"


def test_image_starts_the_pipeline():
    dockerfile = (ROOT / FINETUNE / "Dockerfile").read_text().replace("\\\n", " ")
    last_stage = re.split(r"(?m)^FROM ", dockerfile)[-1]
    start = {
        name: json.loads(value) for name, value in re.findall(r"(?m)^(ENTRYPOINT|CMD)\s+(.*)$", last_stage)
    }
    assert " ".join([*start.get("ENTRYPOINT", []), *start.get("CMD", [])]) == "python main.py run"
