"""MLflow tracking-server REST client for the recsys registry e2e (change recsys-auto-train).

Black box: everything here goes through the MLflow REST API of the stack (default
http://localhost:5050); nothing imports recsys code. Registry champions are seeded by running the
monorepo copy of `modelregistry` (its public `seed`) in a subprocess, so the e2e never imports implementation code itself.

    MLFLOW_URL   default http://localhost:5050

Metric names are stored by the library with `@` encoded, so `ndcg@10` reads back as `ndcg_at_10`.
"""

from __future__ import annotations

import os
import subprocess
import sys
import textwrap
import time
from pathlib import Path

import httpx

_REPO = Path(__file__).resolve().parents[3]
LIB_SRC = _REPO / "packages" / "python" / "modelregistry" / "src"

RECSYS_MODELS = ("recsys-als", "recsys-gbdt", "recsys-two-tower")
EVAL_PROTOCOL = "leave-last-new-item-v1"  # the constant the recsys job stamps

# Metrics of a champion the nightly candidate beats, and of one nothing can beat.
WEAK = {
    "recsys-als": {"ndcg@10": 0.001, "coverage@10": 0.001},
    "recsys-gbdt": {"ndcg@10": 0.001, "recall@10": 0.001},
    "recsys-two-tower": {"recall@10": 0.001, "coverage@10": 0.001},
}
# ndcg and coverage are in [0, 1]: a 2.0 champion cannot be matched, let alone improved on by 1 %.
STRONG = {
    "recsys-als": {"ndcg@10": 2.0, "coverage@10": 2.0},
    "recsys-gbdt": {"ndcg@10": 2.0, "recall@10": 2.0},
    "recsys-two-tower": {"recall@10": 2.0, "coverage@10": 2.0},
}


def mlflow_url() -> str:
    return os.getenv("MLFLOW_URL", "http://localhost:5050").rstrip("/")


class MlflowRegistry:
    def __init__(self, base: str | None = None) -> None:
        self.base = (base or mlflow_url()).rstrip("/")
        self.http = httpx.Client(timeout=30.0)

    # ── plumbing ──────────────────────────────────────────────────────────
    def _call(self, method: str, path: str, *, params=None, body=None) -> dict:
        resp = self.http.request(method, f"{self.base}{path}", params=params, json=body)
        if resp.status_code >= 300:
            raise AssertionError(f"mlflow {method} {path} -> {resp.status_code}: {resp.text[:300]}")
        return resp.json() if resp.content else {}

    def healthy(self) -> bool:
        try:
            return self.http.get(f"{self.base}/health", timeout=3.0).status_code == 200
        except httpx.HTTPError:
            return False

    def wait_healthy(self, timeout_s: float = 120.0) -> None:
        deadline = time.monotonic() + timeout_s
        while time.monotonic() < deadline:
            if self.healthy():
                return
            time.sleep(1.0)
        raise AssertionError(f"MLflow at {self.base} not healthy after {timeout_s:.0f}s")

    # ── registered models ─────────────────────────────────────────────────
    def registered_models(self, prefix: str = "recsys-") -> list[str]:
        names: list[str] = []
        token = None
        while True:
            params = {"max_results": 100, **({"page_token": token} if token else {})}
            data = self._call("GET", "/api/2.0/mlflow/registered-models/search", params=params)
            names += [m["name"] for m in data.get("registered_models", [])]
            token = data.get("next_page_token")
            if not token:
                break
        return sorted(n for n in names if n.startswith(prefix))

    def delete_model(self, name: str) -> None:
        self._call("DELETE", "/api/2.0/mlflow/registered-models/delete", body={"name": name})

    def reset_registry(self, prefix: str = "recsys-") -> None:
        """Delete every registered model whose name starts with `prefix` (D13 reset)."""
        for name in self.registered_models(prefix):
            self.delete_model(name)
        left = self.registered_models(prefix)
        assert not left, f"registered models survived the reset: {left}"

    def versions(self, name: str) -> list[dict]:
        out: list[dict] = []
        token = None
        while True:
            params = {"filter": f"name='{name}'", "max_results": 200}
            if token:
                params["page_token"] = token
            data = self._call("GET", "/api/2.0/mlflow/model-versions/search", params=params)
            out += data.get("model_versions", [])
            token = data.get("next_page_token")
            if not token:
                break
        return sorted(out, key=lambda v: int(v["version"]))

    def newest_version(self, name: str) -> dict | None:
        found = self.versions(name)
        return found[-1] if found else None

    @staticmethod
    def tags(version: dict) -> dict[str, str]:
        raw = version.get("tags") or []
        if isinstance(raw, dict):
            return dict(raw)
        return {t["key"]: t["value"] for t in raw}

    def alias(self, name: str, alias: str) -> int | None:
        """Version number the alias names, or None when the alias (or the model) is absent."""
        resp = self.http.get(
            f"{self.base}/api/2.0/mlflow/registered-models/alias",
            params={"name": name, "alias": alias},
        )
        if resp.status_code == 200:
            return int(resp.json()["model_version"]["version"])
        return None

    # ── seeding (modelregistry `seed`, run as the library's own caller) ──
    def seed(self, model: str, metrics: dict[str, float], *, protocol: str | None = EVAL_PROTOCOL):
        lineage = {"data_version": "e2e-seed"}
        if protocol is not None:
            lineage["eval_protocol"] = protocol
        code = textwrap.dedent(f"""
            from modelregistry import seed
            seed({model!r}, {metrics!r}, {lineage!r}, "e2e seeded champion")
            """)
        env = {**os.environ, "PYTHONPATH": str(LIB_SRC), "MLFLOW_TRACKING_URI": self.base}
        proc = subprocess.run(
            [sys.executable, "-c", code],
            capture_output=True,
            text=True,
            env=env,
            timeout=180,
            check=False,
        )
        assert proc.returncode == 0, f"seed({model}) failed: {proc.stderr[-800:]}"

    # ── runs ──────────────────────────────────────────────────────────────
    def run(self, run_id: str) -> dict:
        return self._call("GET", "/api/2.0/mlflow/runs/get", params={"run_id": run_id})["run"]

    def run_metrics(self, run_id: str) -> dict[str, float]:
        """Latest value of every metric of the run, keyed as stored (`ndcg_at_10`)."""
        return {
            m["key"]: float(m["value"]) for m in self.run(run_id).get("data", {}).get("metrics", [])
        }
