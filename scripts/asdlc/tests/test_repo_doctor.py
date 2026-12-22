from __future__ import annotations

import shutil
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
DOCTOR = ROOT / "scripts/repo_doctor.py"
GHOST = "E2E_GHOST_SETTING"


def doctor(root: Path) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, str(DOCTOR), "--root", str(root)], capture_output=True, text=True, timeout=300
    )


def test_readme_env_var_that_no_code_reads_fails_the_doctor(tmp_path):
    for name in ("docker-compose.services.yaml", "AGENTS.md"):
        shutil.copy(ROOT / name, tmp_path / name)
    shutil.copytree(ROOT / "team-referral", tmp_path / "team-referral", ignore=shutil.ignore_patterns("generated"))
    clean = doctor(tmp_path)
    assert clean.returncode == 0, clean.stdout
    readme = tmp_path / "team-referral/README.md"
    lines = readme.read_text(encoding="utf-8").splitlines()
    header = next(i for i, line in enumerate(lines) if line.startswith("| Variable"))
    lines.insert(header + 2, f"| `{GHOST}` | `unset` |")
    readme.write_text("\n".join(lines) + "\n", encoding="utf-8")
    run = doctor(tmp_path)
    assert run.returncode != 0, run.stdout
    assert [line for line in run.stdout.splitlines() if "team-referral" in line and GHOST in line]


def test_real_workspace_documents_only_env_vars_the_code_reads():
    run = doctor(ROOT)
    assert run.returncode == 0, run.stdout
    assert "documents env var" not in run.stdout
