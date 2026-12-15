from pathlib import Path

import yaml

COMPOSE = Path(__file__).resolve().parents[2] / "platform-core" / "infra" / "docker-compose.yaml"
LANGFUSE_SERVICES = [
    "langfuse-web",
    "langfuse-worker",
    "postgres-langfuse",
    "clickhouse",
    "redis-langfuse",
]


def _services():
    return yaml.safe_load(COMPOSE.read_text())["services"]


def _depends(service):
    deps = service.get("depends_on") or {}
    return set(deps if isinstance(deps, list) else deps.keys())


def test_profile_off_by_default():
    services = _services()
    for name in LANGFUSE_SERVICES:
        assert services[name].get("profiles") == ["langfuse"], name
    for name, svc in services.items():
        if name in LANGFUSE_SERVICES:
            continue
        assert not (_depends(svc) & set(LANGFUSE_SERVICES)), name
    assert "langfuse" not in (services["minio-init"].get("profiles") or [])


def test_stores_are_dedicated():
    services = _services()
    for name in ("langfuse-web", "langfuse-worker"):
        env = services[name]["environment"]
        assert env["DATABASE_URL"].split("@")[1].split(":")[0] == "postgres-langfuse"
        assert env["REDIS_HOST"] == "redis-langfuse"
        assert env["REDIS_AUTH"]
        assert env["CLICKHOUSE_URL"].startswith("http://clickhouse:")


def test_images_carry_explicit_non_latest_tag():
    services = _services()
    for name in LANGFUSE_SERVICES:
        image = services[name]["image"]
        assert ":" in image.rsplit("/", 1)[-1], name
        assert image.rsplit(":", 1)[1] != "latest", name


def test_minio_init_creates_langfuse_events_bucket():
    entrypoint = _services()["minio-init"]["entrypoint"]
    assert "mc mb --ignore-existing local/langfuse-events" in entrypoint
    env = _services()["langfuse-web"]["environment"]
    assert env["LANGFUSE_S3_EVENT_UPLOAD_BUCKET"] == "langfuse-events"


GITOPS_VALUES = (
    Path(__file__).resolve().parents[2] / "platform-gitops" / "platform" / "langfuse" / "values.yaml"
)


def test_compose_langfuse_writes_legacy_trace_tables_for_team_eval():
    services = _services()
    for name in ("langfuse-web", "langfuse-worker"):
        assert services[name]["environment"]["LANGFUSE_MIGRATION_V4_WRITE_MODE"] == "dual", name


def test_gitops_langfuse_does_not_set_v4_write_mode():
    env = yaml.safe_load(GITOPS_VALUES.read_text())["langfuse"].get("additionalEnv") or []
    assert "LANGFUSE_MIGRATION_V4_WRITE_MODE" not in {item["name"] for item in env}
