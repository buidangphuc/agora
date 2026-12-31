from __future__ import annotations

import re
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[3]
INFRA = ROOT / "infra/compose/infra.yaml"
SERVICES = ROOT / "infra/compose/services.yaml"
TOPICS = ROOT / "infra/compose/topics.txt"
OVERLAYS = ROOT / "e2e/compose"
OBSERVABILITY = {"kafka-ui", "jaeger", "prometheus", "grafana", "otel-collector", "loki", "alloy"}
LANGFUSE = {"postgres-langfuse", "clickhouse", "redis-langfuse", "langfuse-worker", "langfuse-web"}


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
    assert checks["infra.yaml:qdrant"][:3] == ["CMD", "bash", "-c"]


def test_postgres_is_healthy_only_when_it_accepts_network_connections():
    checks = {n: " ".join(s["healthcheck"]["test"]) for n, s in services(INFRA).items() if "pg_isready" in str(s.get("healthcheck"))}
    assert len(checks) == 3
    assert [n for n, t in checks.items() if "-h 127.0.0.1" not in t] == []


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
    job = services(SERVICES)["forecast"]
    assert job["profiles"] == ["forecast"]
    assert "analytics_data:/data:ro" in job["volumes"]
    assert "REDIS_URL=redis://redis:6379/3" in job["environment"]
    assert "user" not in job
    build = job["build"]
    dockerfile = (ROOT / build["context"] / build["dockerfile"]).read_text()
    stage = re.split(r"(?m)^FROM ", dockerfile)
    target = next(s for s in stage if s.split("\n", 1)[0].endswith(f"AS {build['target']}"))
    assert re.findall(r"(?m)^USER (\S+)", target) == ["1001"]


def test_frontend_images_build_from_the_root_with_their_own_ignore_list():
    for name, app in (("buyer", "apps/buyer"), ("seller", "apps/seller"), ("admin", "apps/admin"), ("shipping", "apps/shipping")):
        build = services(SERVICES)[name]["build"]
        assert (build["context"], build["dockerfile"]) == (".", f"{app}/Dockerfile")
        lines = (ROOT / app / "Dockerfile.dockerignore").read_text().split()
        assert lines[0] == "*"
        allowed = [line for line in lines if line.startswith("!")]
        assert f"!{app}" in allowed
        denied = lines[lines.index(allowed[-1]) + 1:]
        assert {"**/node_modules", "**/.next", "**/.env*"} <= set(denied)


def test_images_that_read_the_variant_options_get_the_list():
    folder = "contracts/variant-options"
    for app in ("buyer", "seller"):
        assert f"!{folder}" in (ROOT / f"apps/{app}/Dockerfile.dockerignore").read_text().split()
        build = (ROOT / f"apps/{app}/Dockerfile").read_text().split("npm run build")[0]
        assert f"COPY {folder} ./{folder}\n" in build
    assert f"!{folder}" in (ROOT / "infra/docker/go.Dockerfile.dockerignore").read_text().split()


def test_images_that_read_the_admin_units_get_the_files():
    folder = "contracts/admin-units"
    for app in ("buyer", "seller", "admin", "shipping"):
        assert f"!{folder}" in (ROOT / f"apps/{app}/Dockerfile.dockerignore").read_text().split()
        build = (ROOT / f"apps/{app}/Dockerfile").read_text().split("npm run build")[0]
        assert f"COPY {folder} ./{folder}\n" in build
    assert f"!{folder}" in (ROOT / "infra/docker/go.Dockerfile.dockerignore").read_text().split()


def test_recsys_image_has_its_own_ignore_list():
    assert not (ROOT / ".dockerignore").exists()
    lines = (ROOT / "contexts/ai/recsys/Dockerfile.dockerignore").read_text().splitlines()
    assert [line for line in lines if line.startswith("!")] == ["!contexts/ai/recsys", "!packages/python/modelregistry"]


def test_a_plain_up_starts_no_observability_or_langfuse_service():
    infra = services(INFRA)
    assert {n for n, s in infra.items() if s.get("profiles") == ["observability"]} == OBSERVABILITY
    assert {n for n, s in infra.items() if s.get("profiles") == ["langfuse"]} == LANGFUSE


def test_ai_can_export_spans_and_does_not_by_default():
    ai = services(SERVICES)["ai"]
    assert "otel" in ai["build"]["args"]["UV_EXTRAS"].split()
    env = dict(item.split("=", 1) for item in ai["environment"])
    assert env["OTEL_EXPORTER_OTLP_ENDPOINT"] == "${AI_OTEL_EXPORTER_OTLP_ENDPOINT:-}"
    assert env["OTEL_SERVICE_NAME"] == "ai"


def test_search_uses_the_model_server_of_the_plain_stack():
    standing = services(OVERLAYS / "standing.yaml")
    for name in ("search", "search-indexer"):
        svc = services(SERVICES)[name]
        assert svc["environment"]["MODEL_SERVER_URL"] == "http://modelserve:8100"
        assert svc["depends_on"]["modelserve"] == {"condition": "service_healthy"}
        assert "MODEL_SERVER_URL" not in standing[name]["environment"]
        assert "depends_on" not in standing[name]


def test_a_plain_up_is_complete_on_its_own():
    every = {**services(INFRA), **services(SERVICES)}
    default = {name: svc for name, svc in every.items() if not svc.get("profiles")}
    built = {svc["image"] for svc in default.values() if svc.get("build")}
    for name, svc in default.items():
        if svc.get("image", "").endswith(":local"):
            assert svc["image"] in built, f"{name} needs {svc['image']}, which a plain up does not build"
        assert set(svc.get("depends_on") or ()) <= set(default), name


def test_the_topic_job_creates_the_topics_of_the_mounted_file():
    job = services(SERVICES)["redpanda-init"]
    assert "./infra/compose/topics.txt:/topics.txt:ro" in job["volumes"]
    assert "rpk topic create $$(cat /topics.txt) " in "\n".join(job["command"])
    topics = TOPICS.read_text().splitlines()
    assert topics == sorted(set(topics))
    assert all(re.fullmatch(r"[a-z0-9-]+(\.[a-z0-9-]+)+", topic) for topic in topics)


def test_no_scenario_overlay_repeats_the_standing_settings():
    standing = services(OVERLAYS / "standing.yaml")
    for path in sorted(OVERLAYS.glob("*.override.yaml")):
        for name, svc in services(path).items():
            env = svc.get("environment") or {}
            env = dict(item.split("=", 1) for item in env) if isinstance(env, list) else env
            shared = (standing.get(name) or {}).get("environment") or {}
            assert not {k for k, v in env.items() if shared.get(k) == v}, f"{path.name}: {name}"
