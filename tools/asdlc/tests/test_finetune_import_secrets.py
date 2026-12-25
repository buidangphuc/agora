from __future__ import annotations

import json
import shutil
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
FINETUNE = "contexts/ai/finetune"
REVIEWED_PROSE = ("Secret Keyword", "0ba74844ba26f12b46d9de5d04cd20b361c98251")


def _run(*args: str, cwd: Path = ROOT) -> str:
    out = subprocess.run(args, cwd=cwd, capture_output=True, text=True, timeout=900)
    assert out.returncode == 0, out.stderr[:400]
    return out.stdout


def _imported_tip() -> str:
    merge = _run("git", "log", "--format=%H", "--grep=^git-subtree-dir: platform-finetune$", "-n", "1").strip()
    assert merge, "the subtree import commit is not in the history"
    _, _, tip = _run("git", "rev-list", "--parents", "-n", "1", merge).split()
    return tip


def _findings(cwd: Path, *files: str) -> dict[str, set[tuple[str, str]]]:
    scanner = ["detect-secrets"] if shutil.which("detect-secrets") else ["uvx", "detect-secrets"]
    results = json.loads(_run(*scanner, "scan", "--all-files", *files, cwd=cwd))["results"]
    return {name: {(hit["type"], hit["hashed_secret"]) for hit in hits} for name, hits in results.items()}


def test_detect_secrets_zero_findings():
    tracked = _run("git", "ls-files", FINETUNE).splitlines()
    assert tracked
    assert _findings(ROOT, *tracked) == {}


def test_detect_secrets_zero_findings_in_the_imported_history(tmp_path):
    (tmp_path / "history.patch").write_text(_run("git", "log", "-p", "-m", "--format=commit %H", _imported_tip()))
    (tmp_path / "probe.txt").write_text("key = '" + "AKIA" + "Z7" * 8 + "'\n")
    found = _findings(tmp_path, "history.patch", "probe.txt")
    assert {kind for kind, _ in found.pop("probe.txt")} == {"AWS Access Key"}
    assert found == {"history.patch": {REVIEWED_PROSE}}
