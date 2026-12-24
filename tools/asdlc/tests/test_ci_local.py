from __future__ import annotations

import os
import shutil
import subprocess
from pathlib import Path

import pytest

SCRIPT = Path(__file__).resolve().parents[1] / "ci_local.sh"
PROTO = "contracts"
MESSAGE = 'syntax = "proto3";\npackage demo.v1;\nmessage Demo {\n  string a = 1;\n%s}\n'


def git(root: Path, *args: str) -> str:
    identity = ["-c", "user.name=t", "-c", "user.email=t@example.com"]
    done = subprocess.run(["git", *identity, *args], cwd=root, check=True, capture_output=True, text=True)
    return done.stdout.strip()


@pytest.fixture
def repo(tmp_path: Path) -> Path:
    git(tmp_path, "init", "-q", "-b", "work")
    proto = tmp_path / PROTO / "demo/v1/demo.proto"
    proto.parent.mkdir(parents=True)
    proto.write_text(MESSAGE % "  string b = 2;\n")
    (tmp_path / PROTO / "buf.yaml").write_text("version: v2\n")
    git(tmp_path, "add", ".")
    git(tmp_path, "commit", "-q", "-m", "base")
    return tmp_path


def run(root: Path, *jobs: str, base: str | None = None) -> subprocess.CompletedProcess[str]:
    env = {k: v for k, v in os.environ.items() if k != "BASE" and not k.startswith("GIT_")}
    if base is not None:
        env["BASE"] = base
    return subprocess.run(["bash", str(SCRIPT), *jobs], cwd=root, env=env, capture_output=True, text=True, timeout=120)


def test_an_unknown_base_fails_before_any_job(repo: Path) -> None:
    result = run(repo, "security", base="no-such-ref")
    assert result.returncode == 2, result.stdout
    assert "unknown base ref: no-such-ref" in result.stderr
    assert "=== security" not in result.stdout


def test_the_default_base_is_origin_main(repo: Path) -> None:
    missing = run(repo, "security")
    assert missing.returncode == 2, missing.stdout
    assert "unknown base ref: origin/main" in missing.stderr
    git(repo, "update-ref", "refs/remotes/origin/main", "HEAD")
    found = run(repo, "security")
    assert found.returncode == 0, found.stderr
    assert "summary (base=origin/main)" in found.stdout


@pytest.mark.skipif(shutil.which("buf") is None, reason="buf not installed")
def test_the_proto_job_compares_with_a_remote_tracking_base(repo: Path) -> None:
    git(repo, "update-ref", "refs/remotes/origin/main", "HEAD")
    assert run(repo, "proto").returncode == 0
    (repo / PROTO / "demo/v1/demo.proto").write_text(MESSAGE % "")
    broken = run(repo, "proto")
    assert broken.returncode == 1
    assert 'field "2" with name "b" on message "Demo" was deleted' in broken.stdout + broken.stderr


@pytest.mark.skipif(shutil.which("buf") is None, reason="buf not installed")
def test_the_proto_job_finds_the_contract_of_a_base_that_holds_it_elsewhere(repo: Path) -> None:
    git(repo, "mv", PROTO, "older-place")
    git(repo, "commit", "-q", "-m", "older base")
    git(repo, "update-ref", "refs/remotes/origin/main", "HEAD")
    git(repo, "mv", "older-place", PROTO)
    assert run(repo, "proto").returncode == 0
    (repo / PROTO / "demo/v1/demo.proto").write_text(MESSAGE % "")
    broken = run(repo, "proto")
    assert broken.returncode == 1
    assert 'field "2" with name "b" on message "Demo" was deleted' in broken.stdout + broken.stderr


def test_the_specs_job_accepts_a_deleted_plan(repo: Path) -> None:
    tools = repo / "tools/asdlc"
    tools.mkdir(parents=True)
    for name in ("spec_job.sh", "unit_path.sh", "units.py", "cross_change_check.py"):
        shutil.copy(SCRIPT.parent / name, tools / name)
    shutil.copy(SCRIPT.parents[2] / "units.yaml", repo / "units.yaml")
    plan = repo / "plans/finished/slices.yaml"
    plan.parent.mkdir(parents=True)
    plan.write_text("initiative: finished\nslices: []\n")
    git(repo, "add", ".")
    git(repo, "commit", "-q", "-m", "a finished plan")
    git(repo, "rm", "-q", plan.relative_to(repo).as_posix())
    git(repo, "commit", "-q", "-m", "delete the plan")
    result = run(repo, "specs", base="HEAD~1")
    assert result.returncode == 0, result.stdout + result.stderr
