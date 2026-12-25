"""The finetune image builds on a host without a GPU (add-platform-finetune)."""

from __future__ import annotations

import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[4]


def test_image_builds_cpu_host():
    build = subprocess.run(
        ["docker", "build", "-t", "agora-finetune:e2e-cpu", "contexts/ai/finetune"],
        cwd=ROOT,
        capture_output=True,
        text=True,
        timeout=1800,
    )
    assert build.returncode == 0, f"docker build failed: {build.stderr[-600:]}"
