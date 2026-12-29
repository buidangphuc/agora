from __future__ import annotations

import json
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
