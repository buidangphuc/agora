from __future__ import annotations

from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[3]


def test_minio_init_never_changes_the_objects_of_a_bucket():
    service = yaml.safe_load((ROOT / "infra/compose/infra.yaml").read_text())["services"]["minio-init"]
    assert "command" not in service
    script = service["entrypoint"].split('"')[1]
    statements = [" ".join(line.split()) for line in script.split(";") if line.strip()]
    assert [line for line in statements if "mlflow-artifacts" in line] == [
        "mc mb --ignore-existing local/mlflow-artifacts"
    ]
    allowed = ("mc alias set local ", "mc mb --ignore-existing local/", "mc anonymous set download local/listing-images", "exit 0")
    assert [line for line in statements if not line.startswith(allowed)] == []
