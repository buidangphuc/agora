import os
import shutil
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
FILES = ("tools/githooks/post-checkout", "tools/devenv/worktree.sh")


def git(cwd, *args):
    done = subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@local", *args], cwd=cwd, capture_output=True, text=True, env={**os.environ, **ENV})
    assert done.returncode == 0, done.stderr
    return done.stdout + done.stderr


ENV = {}


@pytest.fixture
def source(tmp_path, monkeypatch):
    tools = tmp_path / "bin"
    tools.mkdir()
    for name, body in {"make": 'mkdir -p packages/go/gen\n[ "$2" != proto ] || echo made > packages/go/gen/stub', "npm": "exit 0", "uv": "mkdir -p e2e/.venv"}.items():
        (tools / name).write_text(f"#!/usr/bin/env bash\n{body}\n")
        (tools / name).chmod(0o755)
    monkeypatch.setitem(ENV, "PATH", f"{tools}:{os.environ['PATH']}")
    root = tmp_path / "agora"
    for name in FILES:
        (root / name).parent.mkdir(parents=True, exist_ok=True)
        shutil.copy(ROOT / name, root / name)
    for name in ("contracts/a.proto", "e2e/a", "package-lock.json"):
        (root / name).parent.mkdir(parents=True, exist_ok=True)
        (root / name).write_text("x")
    (root / ".gitignore").write_text("gen/\nnode_modules\n.venv\n")
    git(root, "init", "-q", "-b", "main")
    git(root, "add", "-A")
    git(root, "commit", "-q", "-m", "base")
    git(root, "config", "core.hooksPath", "tools/githooks")
    for folder in ("node_modules/a", "packages/go/gen"):
        (root / folder).mkdir(parents=True)
    (root / "packages/go/gen/stub").write_text("copied\n")
    return root


def test_only_a_new_worktree_beside_the_checkout_is_prepared(source):
    beside, elsewhere = source.parent / "agora-topic", source.parent / "other"
    assert "ready" in git(source, "worktree", "add", str(beside), "-b", "topic")
    assert (beside / "node_modules/a").is_dir() and (beside / "e2e/.venv").is_dir()
    assert "ready" not in git(source, "worktree", "add", str(elsewhere), "-b", "other")
    assert not (elsewhere / "node_modules").exists()
    assert "ready" not in git(source, "switch", "-c", "next")


@pytest.mark.parametrize("stamp, wanted", [("current", "copied\n"), ("older", "made\n"), (None, "made\n")])
def test_a_worktree_never_gets_the_go_stubs_of_another_contract(source, stamp, wanted):
    if stamp:
        contract = git(source, "rev-parse", "HEAD:contracts").strip()
        (source / "packages/go/gen/.contract").write_text((contract if stamp == "current" else "0" * 40) + "\n")
    git(source, "worktree", "add", str(source.parent / "agora-topic"), "-b", "topic")
    assert (source.parent / "agora-topic/packages/go/gen/stub").read_text() == wanted


def test_a_failed_preparation_keeps_the_worktree(source, tmp_path):
    (tmp_path / "bin/uv").write_text("#!/bin/sh\nexit 1\n")
    shown = git(source, "worktree", "add", str(source.parent / "agora-topic"), "-b", "topic")
    assert "tools/devenv/worktree.sh" in shown
    assert (source.parent / "agora-topic/contracts/a.proto").exists()
