"""Run the real recsys image against the stack for featurestore-item-attributes.

Same isolation as mlr_job_flow (a Redis DB and Qdrant collections per xdist worker, serving data never
touched), with the driver fir_job_driver.py.
"""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import tempfile
from pathlib import Path
from typing import Any

from config.settings import get_settings

_DRIVER = Path(__file__).with_name("fir_job_driver.py")
_REGISTRY_SUPPORT = Path(__file__).with_name("registry_support.py")
_ATTRIBUTES_SUPPORT = Path(__file__).with_name("item_attributes_support.py")
_FEATURE_VIEWS = Path(__file__).with_name("feature_views.py")
_TIMEOUT_S = 900


def run_plan(steps: list[dict[str, Any]]) -> list[dict[str, Any]]:
    """Execute the driver plan and return one result dict per step."""
    settings = get_settings()
    idx = int(os.environ.get("PYTEST_XDIST_WORKER", "gw0").removeprefix("gw") or 0)
    work = Path(tempfile.mkdtemp(prefix="fir-e2e-"))
    try:
        shutil.copy(_DRIVER, work / "driver.py")
        shutil.copy(_REGISTRY_SUPPORT, work / "registry_support.py")
        shutil.copy(_ATTRIBUTES_SUPPORT, work / "item_attributes_support.py")
        shutil.copy(_FEATURE_VIEWS, work / "feature_views.py")
        plan = {"namespace": f"e2e_fir_gw{idx}", "redis_db": 10 + idx, "steps": steps}
        (work / "plan.json").write_text(json.dumps(plan))
        work.chmod(0o777)  # the job image runs as uid 1001
        subprocess.run(
            ["docker", "run", "--rm", "--network", settings.stack_network, "-v", f"{work}:/work",
             "-e", "QDRANT_URL=http://qdrant:6333", "-e", "REDIS_HOST=redis",
             "--entrypoint", "python", settings.recsys_image, "/work/driver.py"],
            check=True, capture_output=True, text=True, timeout=_TIMEOUT_S,
        )  # fmt: skip
        return json.loads((work / "result.json").read_text())["steps"]
    finally:
        shutil.rmtree(work, ignore_errors=True)
