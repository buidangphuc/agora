from __future__ import annotations

import json
import re
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]


def _compose(*args: str) -> str:
    out = subprocess.run(
        ["docker", "compose", "-f", "compose.yaml", *args], cwd=ROOT, capture_output=True, text=True, timeout=180
    )
    assert out.returncode == 0, out.stderr[:400]
    return out.stdout


def test_finetune_runs_only_in_the_jobs_profile():
    assert "finetune" not in _compose("config", "--services").split()
    assert "finetune" in _compose("--profile", "jobs", "config", "--services").split()
    service = json.loads(_compose("--profile", "jobs", "config", "--format", "json"))["services"]["finetune"]
    assert service["profiles"] == ["jobs"]
    env = service["environment"]
    assert env["MLFLOW_TRACKING_URI"] == "http://mlflow:5050"
    for key in ("MLFLOW_S3_ENDPOINT_URL", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY"):
        assert env.get(key), key


def test_the_finetune_check_installs_the_lock_and_swallows_no_failure():
    gate = (ROOT / "tools/asdlc/ci_local.sh").read_text()
    case = re.search(r"(?ms)^    finetune\)\n(.*?);;$", gate)
    assert case
    steps = [line.strip() for line in case[1].splitlines() if line.strip()]
    assert steps == ["py_env 3.11 --extra dev --extra cpu", "python -m pytest tests -q"]
    installer = re.search(r"(?ms)^py_env\(\) \{.*?^\}", gate)
    assert installer
    installs = [line.strip() for line in installer[0].splitlines() if line.strip().startswith("uv sync")]
    assert installs == ['uv sync -q --frozen "$@"']
