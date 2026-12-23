"""Static checks for the finetune subtree import (add-platform-finetune, spec requirement
"The finetune pipeline is imported with history and without its serving half").

No stack: git plumbing, file reads and detect-secrets only.
"""

from __future__ import annotations

import json
import shutil
import tempfile
from pathlib import Path

import pytest

from tests.e2e.static.pft_support import FINETUNE, GITOPS, ROOT, git, run

SERVING_HALF = [
    "src/datascience/serve",
    "src/datascience/package.py",
    "src/datascience/optimize.py",
    "src/datascience/serve_analyzer.py",
    "config/serving.yaml",
    "ops/serve-cpu",
]
# Tokens by which a compose service or a gitops manifest could reference the serving half.
SERVING_TOKENS = [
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
]


def _subtree_split_parent() -> str:
    """The imported MLOps history tip: second parent of the `git subtree add` commit."""
    out = git(
        "log", "--format=%H", "--grep=^git-subtree-dir: platform-finetune$", "-n", "1"
    ).strip()
    assert out, "no `git subtree add --prefix=platform-finetune` commit found in history"
    parents = git("rev-list", "--parents", "-n", "1", out).split()
    assert len(parents) == 3, f"subtree add commit {out[:8]} is not a merge of the MLOps history"
    return parents[2]


# --- scenario: History is kept and the local stack is dropped ----------------------------------


def test_history_kept_and_local_stack_dropped():
    # `git log` on the path lists only the merge for a subtree add (the MLOps commits sit
    # at the repo root on the second parent), so count the imported history by ancestry instead.
    imported = int(git("rev-list", "--count", _subtree_split_parent()).strip())
    assert imported > 1, f"expected more than one MLOps commit, found {imported}"
    assert not (
        FINETUNE / "ops" / "docker-compose.yml"
    ).exists(), "contexts/ai/finetune/ops/docker-compose.yml must be deleted (local stack dropped)"
    assert git("ls-files", "contexts/ai/finetune/ops/docker-compose.yml").strip() == ""


# --- scenario: The serving half is gone --------------------------------------------------------


def test_serving_half_is_gone():
    tracked = git("ls-files", *[f"contexts/ai/finetune/{rel}" for rel in SERVING_HALF]).split()
    assert not tracked, f"serving files still tracked: {tracked}"

    manifests = sorted(GITOPS.rglob("*.yaml"))
    assert any("finetune" in str(f) for f in manifests), "no finetune manifest was scanned"
    hits = [
        f"{f.relative_to(ROOT)}: {token}"
        for f in [ROOT / "infra/compose/services.yaml", *manifests]
        for token in SERVING_TOKENS
        if token in f.read_text("utf-8", errors="ignore")
    ]
    assert not hits, f"compose/gitops reference the serving half: {hits}"


# --- scenario: Artifacts are not committed -----------------------------------------------------


def test_artifacts_untracked():
    assert git("ls-files", "contexts/ai/finetune/artifacts").strip() == ""
    ignored = run(["git", "check-ignore", "-q", "contexts/ai/finetune/artifacts/registry/x"])
    assert ignored.returncode == 0, "contexts/ai/finetune/artifacts/ is not gitignored"


# --- scenario: The imported history has no secrets ---------------------------------------------


def _detect_secrets() -> list[str]:
    if shutil.which("detect-secrets"):
        return ["detect-secrets"]
    if shutil.which("uvx"):
        return ["uvx", "detect-secrets"]
    pytest.fail("detect-secrets is not installed (pip install detect-secrets, or have uvx)")


def _findings(args: list[str]) -> dict:
    res = run([*_detect_secrets(), "scan", "--all-files", *args], timeout=900)
    assert res.returncode == 0, f"detect-secrets failed: {res.stderr[:400]}"
    return json.loads(res.stdout)["results"]


def _summary(found: dict) -> dict:
    return {k: sorted({x["type"] for x in v}) for k, v in found.items()}


def test_detect_secrets_zero_findings():
    files = [f for f in git("ls-files", "contexts/ai/finetune").splitlines() if f]
    assert files, "contexts/ai/finetune has no tracked files"
    tree = _findings(files)
    with tempfile.TemporaryDirectory() as tmp:
        # every patch of the imported MLOps history (all commits incl. merges), as one text file
        log = Path(tmp) / "mlops-history.patch"
        log.write_text(
            git("log", "-p", "-m", "--format=commit %H", _subtree_split_parent()), "utf-8"
        )
        history = _findings([str(log)])
    assert not tree, f"secrets in the imported tree: {_summary(tree)}"
    assert not history, f"secrets in the imported history: {_summary(history)}"
