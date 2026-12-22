from __future__ import annotations

import re
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[3]
INFRA = ROOT / "platform-core/infra/docker-compose.yaml"
SERVICES = ROOT / "docker-compose.services.yaml"


def services(path: Path) -> dict:
    return yaml.safe_load(path.read_text())["services"]


def test_no_healthcheck_probes_dev_tcp_through_sh():
    checks = {
        f"{path.name}:{name}": svc["healthcheck"]["test"]
        for path in (INFRA, SERVICES)
        for name, svc in services(path).items()
        if "healthcheck" in svc
    }
    assert [k for k, t in checks.items() if t[0] == "CMD-SHELL" and "/dev/tcp" in " ".join(t)] == []
    assert checks["docker-compose.yaml:qdrant"][:3] == ["CMD", "bash", "-c"]


def test_every_map_form_qdrant_dependency_waits_for_health():
    deps = {
        name: svc["depends_on"]["qdrant"]
        for name, svc in services(SERVICES).items()
        if isinstance(svc.get("depends_on"), dict) and "qdrant" in svc["depends_on"]
    }
    assert deps
    assert {name: d.get("condition") for name, d in deps.items()} == dict.fromkeys(deps, "service_healthy")


def test_no_infra_image_floats_on_latest():
    images = {name: svc["image"] for name, svc in services(INFRA).items() if "image" in svc}
    assert images
    floating = []
    for name, image in images.items():
        tag = image.split("/")[-1].partition(":")[2]
        if not tag or tag == "latest" or image.rpartition(":")[0] == "minio/mc":
            floating.append(f"{name}: {image}")
    assert floating == []
    assert images["minio-init"].startswith("bitnamilegacy/minio-client:")


def test_forecast_job_reads_the_export_read_only_as_a_non_root_user():
    job = services(SERVICES)["forecast-job"]
    assert job["profiles"] == ["forecast"]
    assert "analytics_data:/data:ro" in job["volumes"]
    assert "REDIS_URL=redis://redis:6379/3" in job["environment"]
    assert "user" not in job
    build = job["build"]
    dockerfile = (ROOT / build["context"] / build["dockerfile"]).read_text()
    stage = re.split(r"(?m)^FROM ", dockerfile)
    target = next(s for s in stage if s.split("\n", 1)[0].endswith(f"AS {build['target']}"))
    assert re.findall(r"(?m)^USER (\S+)", target) == ["1001"]
