from __future__ import annotations

import shlex
from pathlib import Path

import yaml

COMPOSE = Path(__file__).resolve().parents[4] / "infra/compose/infra.yaml"


def test_minio_init_only_creates_the_registry_bucket() -> None:
    entrypoint = yaml.safe_load(COMPOSE.read_text())["services"]["minio-init"]["entrypoint"]
    script = shlex.split(entrypoint)[-1]
    statements = [" ".join(s.split()) for s in script.split(";") if s.strip()]

    assert [s for s in statements if "mlflow-artifacts" in s] == [
        "mc mb --ignore-existing local/mlflow-artifacts"
    ]
    verbs = {tuple(s.split()[:2]) for s in statements}
    assert verbs == {
        ("mc", "alias"),
        ("mc", "mb"),
        ("mc", "anonymous"),
        ("printf", "'%s'"),
        ("exit", "0"),
    }
