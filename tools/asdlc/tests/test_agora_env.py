import contextlib
import json
import re
import sys
import types
from pathlib import Path

import pytest
import yaml

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "devenv"))
import agora_env as ae  # noqa: E402
from envlib import builds, compose, core, e2e, ports, preview, seed, state  # noqa: E402

LOAD_MAP = core.unit_map
SAMPLE_MAP = core.units.UnitMap(
    yaml.safe_load((Path(__file__).parent / "fixtures/units.yaml").read_text(encoding="utf-8")), Path("/r"))


@pytest.fixture(autouse=True)
def sample_map(monkeypatch):
    monkeypatch.setattr(core, "unit_map", lambda src=None: SAMPLE_MAP)


SERVICES = {
    "postgres": {"image": "postgres:16-alpine", "ports": [{"published": "5432", "target": 5432}]},
    "redpanda": {
        "image": "redpandadata/redpanda:v24.3.1",
        "ports": [{"published": "19092", "target": 19092}],
        "command": ["redpanda", "start", "--advertise-kafka-addr=internal://redpanda:9092,external://localhost:19092"],
    },
    "otel-collector": {"image": "otel/opentelemetry-collector-contrib:0.104.0"},
    "identity-migrate": {"image": "agora-identity:local", "depends_on": {"postgres": {}}},
    "identity": {
        "image": "agora-identity:local",
        "build": {"context": "/r", "dockerfile": "infra/docker/go.Dockerfile", "args": {"UNIT": "contexts/identity/identity"}},
        "depends_on": {"identity-migrate": {}},
        "environment": {"KAFKA_BROKERS": "redpanda:9092", "OTEL_EXPORTER_OTLP_ENDPOINT": "http://otel-collector:4317"},
    },
    "order": {
        "image": "agora-order:local",
        "build": {"context": "/r", "dockerfile": "infra/docker/go.Dockerfile", "args": {"UNIT": "contexts/ordering/order"}},
        "environment": {"UPSTREAM_IDENTITY_ADDR": "identity:50053"},
    },
    "referral": {"image": "agora-referral:local", "build": {"context": "/r", "dockerfile": "infra/docker/go.Dockerfile", "args": {"UNIT": "contexts/growth/referral"}}},
    "gateway": {
        "image": "agora-gateway:local",
        "build": {"context": "/r", "dockerfile": "infra/docker/go.Dockerfile", "args": {"UNIT": "edge/gateway"}},
        "ports": [{"published": "8080", "target": 8080}],
        "environment": {
            "JWKS_URL": "http://identity:50063/.well-known/jwks.json",
            "UPSTREAM_ORDER_ADDR": "order:50055",
            "UPSTREAM_REFERRAL_ADDR": "referral:50062",
            "TRUSTED_PROXIES": "buyer",
            "CORS_ORIGINS": "http://localhost:3000",
            "JAEGER_UI_URL": "http://localhost:16686",
        },
    },
}


def migration_job(context, unit, root="/r"):
    return {"image": f"agora-{context}-migrations:local", "command": [unit],
            "build": {"context": root, "dockerfile": "infra/docker/migrations.Dockerfile", "args": {"UNIT": f"contexts/{context}/migrations"}}}


MIGRATED = {
    **SERVICES,
    "identity-migrate": migration_job("identity", "identity"),
    "verification-migrate": migration_job("identity", "verification"),
    "order-migrate": migration_job("ordering", "order"),
}


@pytest.mark.parametrize(("path", "built"), [
    ("contexts/identity/migrations/verification/0002_more.up.sql", {"identity-migrate", "verification-migrate"}),
    ("contexts/identity/identity/main.go", {"identity", "identity-migrate", "verification-migrate"}),
    ("packages/go/pkg/migrate/migrate.go", {"identity", "order", "referral", "gateway", "identity-migrate", "verification-migrate", "order-migrate"}),
    ("edge/gateway/main.go", {"gateway"}),
])
def test_changed_builders_rebuilds_the_migration_images(path, built):
    assert builds.changed_builders(MIGRATED, "/r", [path]) == built


@pytest.mark.parametrize("name", ["identity", "contexts/identity/identity"])
def test_a_named_service_is_built_with_its_migration_image(monkeypatch, name):
    monkeypatch.setattr(compose, "config", lambda src, overlays: MIGRATED)
    monkeypatch.setattr(builds, "branch_changed_files", lambda src: [])
    _, _, owners, _ = ae.cmd_plan(_plan_args(services=[name]))
    assert owners == ["identity", "identity-migrate"]
    override = compose.make_override("q7", MIGRATED, owners, {5432: 1, 19092: 2, 8080: 3})["services"]
    assert override["identity-migrate"]["image"] == override["verification-migrate"]["image"] == "agora-identity-migrations:q7"


def test_slug_drops_branch_prefix_and_normalises():
    assert core.slug("feat/Q7_Q37") == "q7-q37"
    assert core.slug("asdlc/q7-referral-welcome") == "q7-referral-welcome"


def test_closure_follows_depends_on_and_env_hosts_but_not_gateway_fanout():
    got = compose.closure(SERVICES, {"gateway", "referral"})
    assert got == {"gateway", "referral", "identity", "identity-migrate", "postgres", "redpanda"}


def test_closure_adds_the_init_job_of_every_service_it_starts():
    services = {
        **SERVICES,
        "minio": {"image": "minio/minio"},
        "minio-init": {"image": "minio/mc", "depends_on": {"minio": {}}},
        "mlflow": {"image": "mlflow", "depends_on": {"minio": {}}},
    }
    assert compose.closure(services, {"mlflow"}) == {"mlflow", "minio", "minio-init"}
    assert "minio-init" not in compose.closure(services, {"referral"})


def test_closure_follows_owner_upstreams_and_optional_hosts_on_request():
    assert "identity" in compose.closure(SERVICES, {"order"})
    assert "otel-collector" in compose.closure(SERVICES, {"identity"}, with_optional=True)


def test_feature_ports_of_all_slots_are_disjoint_and_below_the_random_port_range():
    seen = [ports.feature_port(p, slot) for slot in range(ports.SLOTS) for p in ports.PORTS]
    assert len(set(seen)) == len(seen) == ports.SLOTS * len(ports.PORTS)
    assert 1024 < min(seen) and max(seen) < 32768


def test_a_port_without_a_place_in_the_table_stops_the_tool():
    with pytest.raises(SystemExit, match="12345"):
        ports.feature_port(12345, 0)


def test_the_port_table_holds_every_port_compose_and_the_overlays_publish(monkeypatch):
    monkeypatch.setattr(core, "unit_map", LOAD_MAP)
    overlays = sorted(str(f.relative_to(core.REPO)) for f in (core.REPO / "e2e" / "compose").glob(f"*{e2e.OVERLAY_SUFFIX}"))
    published = set(compose.publishers(compose.config(core.REPO, [*compose.default_overlays(), *overlays])))
    assert published | {ports.GA4_MOCK} <= set(ports.PORTS)


def test_override_retags_the_images_of_the_owners():
    services = {**SERVICES, "redpanda-init": {"image": "redpandadata/redpanda:v24.3.1", "container_name": "topics"}}
    ov = compose.make_override("q7", services, ["identity"], ports.port_map(services, 0))["services"]
    assert ov["identity"]["image"] == "agora-identity:q7"
    assert not {"container_name", "networks"} & set(ov["identity"])
    assert ov["identity-migrate"]["image"] == "agora-identity:q7"
    assert not {"image", "container_name", "networks"} & set(ov.get("order", {}))


def test_override_remaps_ports_redpanda_and_localhost_env():
    pm = ports.port_map(SERVICES, 0)
    ov = compose.make_override("q7", SERVICES, [], pm)["services"]
    assert ov["gateway"]["ports"].value == [f"127.0.0.1:{ports.feature_port(8080, 0)}:8080"]
    assert "environment" not in ov["gateway"]
    with_fe = {**SERVICES, "buyer": {"image": "agora-buyer:local", "ports": [{"published": "3000", "target": 3000}]}}
    ov_fe = compose.make_override("q7", with_fe, [], ports.port_map(with_fe, 0))["services"]
    assert ov_fe["gateway"]["environment"] == {"CORS_ORIGINS": f"http://localhost:{ports.feature_port(3000, 0)}"}
    assert any(f"external://127.0.0.1:{ports.feature_port(19092, 0)}" in c for c in ov["redpanda"]["command"])
    assert not any("external://localhost" in c for c in ov["redpanda"]["command"])
    dumped = yaml.dump(compose.make_override("q7", SERVICES, [], pm))
    assert "!override" in dumped


def test_rewrite_local_only_touches_published_ports():
    assert ports.rewrite_local("http://localhost:8080,http://localhost:1234", {8080: 38080}) == "http://localhost:38080,http://localhost:1234"


def test_owners_from_slices_skips_contract_owner(tmp_path):
    p = tmp_path / "slices.yaml"
    p.write_text("slices:\n  - {id: a, owner: contracts}\n  - {id: b, owner: order}\n  - {id: c, owner: order}\n")
    assert builds.owners_from_slices(p) == ["order"]


def test_k8s_value_maps_redis_and_public_urls():
    v = preview.k8s_value("http://identity:50063/x,redis:6379,redpanda.marketplace.svc:9092,http://localhost:3000", "fe.local", "api.local")
    assert v == "http://identity:50063/x,valkey:6379,redpanda:9092,http://fe.local"


def test_main_build_passes_frontend_build_args(monkeypatch):
    calls = []
    monkeypatch.setattr(builds, "image_id", lambda ref: None)
    monkeypatch.setattr(builds, "gen_stubs", lambda src, name: None)
    monkeypatch.setattr(compose, "compose", lambda st, *args, **kw: calls.append(args))
    services = {
        "buyer": {"image": "agora-buyer:local", "build": {"context": "/r/apps/buyer"}},
        "referral": SERVICES["referral"],
    }
    st = {"env": core.MAIN, "src": "/r"}
    builds.build(st, services, ["buyer", "referral"])
    fe = next(c for c in calls if c[-1] == "buyer")
    assert "NEXT_PUBLIC_GTM_ID=GTM-E2E0001" in fe
    assert "NEXT_PUBLIC_GATEWAY_URL=http://localhost:8080" in fe
    assert next(c for c in calls if c[-1] == "referral") == ("build", "referral")


def test_frontend_build_args_carry_the_site_url():
    assert compose.frontend_args("buyer", {3000: 33000})["NEXT_PUBLIC_SITE_URL"] == "http://localhost:33000"
    assert compose.frontend_args("buyer", {})["NEXT_PUBLIC_SITE_URL"] == "http://localhost:3000"


def test_each_frontend_knows_its_own_published_origin():
    services = {
        "buyer": {"image": "agora-buyer:local", "ports": [{"published": "3000", "target": 3000}]},
        "seller": {"image": "agora-seller:local", "ports": [{"published": "3001", "target": 3001}]},
    }
    ov = compose.make_override("q7", services, [], {3000: 33000, 3001: 33001})["services"]
    assert ov["buyer"]["environment"]["NEXT_PUBLIC_BUYER_APP_URL"] == "http://localhost:33000"
    assert ov["seller"]["environment"]["NEXT_PUBLIC_SELLER_APP_URL"] == "http://localhost:33001"


def _exports(monkeypatch, tmp_path, env, ports):
    monkeypatch.setattr(compose, "config", lambda src, overlays: SERVICES)
    monkeypatch.setattr(state, "state_dir", lambda e: tmp_path / e)
    st = {"env": env, "project": env, "src": str(tmp_path), "ports": ports, "owners": []}
    return e2e.e2e_exports(st)


def test_feature_env_exports_ipv4_kafka_app_urls_and_redis_port(monkeypatch, tmp_path):
    ports = {"19092": 49092, "3000": 33000, "3001": 33001, "3002": 33002, "6379": 36379, "8080": 38080}
    e = _exports(monkeypatch, tmp_path, "q7", ports)
    assert e["KAFKA_BROKERS"] == "127.0.0.1:49092"
    assert e["SELLER_BASE_URL"] == "http://localhost:33001"
    assert e["ADMIN_BASE_URL"] == "http://localhost:33002"
    assert e["FSM_REDIS_PORT"] == "36379"


def test_feature_env_exports_the_fakes_of_the_standing_overlay(monkeypatch, tmp_path):
    e = _exports(monkeypatch, tmp_path, "q7", {"18099": 48099, "18100": 48100, "18110": 48110})
    assert e["LLM_FAKE_URL"] == "http://localhost:48099"
    assert e["MODELSERVE_URL"] == "http://localhost:48100"
    assert e["TEI_FAKE_URL"] == "http://localhost:48110"


def test_every_env_runs_the_standing_overlay():
    assert compose.default_overlays() == ["e2e/compose/standing.yaml"]
    assert (core.REPO / "e2e/compose/standing.yaml").is_file()


def test_main_env_exports_the_redis_port_for_fsm(monkeypatch, tmp_path):
    e = _exports(monkeypatch, tmp_path, core.MAIN, {})
    assert e["FSM_REDIS_PORT"] == "6379"
    assert e["ADMIN_BASE_URL"] == "http://localhost:3002"


def test_promote_builds_job_only_images_that_exist_locally():
    services = {
        "referral": SERVICES["referral"],
        "featurestore": {"image": "agora-featurestore:local", "build": {"context": "/r/contexts/ai/featurestore"}},
        "featurestore-dataset": {"image": "agora-featurestore:local"},
        "admin": {"image": "agora-admin:local", "build": {"context": "/r/apps/admin"}},
    }
    owners = ["referral", "featurestore", "admin"]
    have = {"agora-featurestore"}
    got = builds.deployed_owners(services, owners, existing={"referral"}, has_image=lambda img: img in have)
    assert got == ["featurestore", "referral"]


def test_down_removes_leftover_job_containers_and_volumes(monkeypatch, tmp_path):
    calls = []
    monkeypatch.setattr(state, "STATE_ROOT", tmp_path)
    monkeypatch.setattr(builds, "env_images", lambda env: [])

    def fake_out(cmd, cwd=None):
        calls.append(cmd)
        if cmd[:3] == ["docker", "ps", "-aq"]:
            return "c1\nc2\n"
        if cmd[:3] == ["docker", "volume", "ls"]:
            return "recs_data\n"
        return ""

    monkeypatch.setattr(core, "out", fake_out)
    monkeypatch.setattr(core, "run", lambda cmd, **kw: calls.append(cmd) or types.SimpleNamespace(returncode=0))
    ae.cmd_down(types.SimpleNamespace(env="recs-attrs", force=True))
    label = "label=com.docker.compose.project=recs-attrs"
    assert ["docker", "ps", "-aq", "--filter", label] in calls
    assert ["docker", "rm", "-f", "c1", "c2"] in calls
    assert ["docker", "volume", "rm", "recs_data"] in calls


def _promote_env(monkeypatch, tmp_path, running, migrate_rc=0, build_fails=False):
    monkeypatch.setattr(state, "STATE_ROOT", tmp_path)
    (tmp_path / "main").mkdir()
    (tmp_path / "main" / "state.json").write_text(json.dumps({"env": "main", "deployed": "a" * 40}))
    src = tmp_path / "src"
    (src / "contexts/identity/identity").mkdir(parents=True)
    services = {
        "postgres": SERVICES["postgres"],
        "redpanda": SERVICES["redpanda"],
        "redis": {"image": "redis:7"},
        "identity-migrate": {"image": "agora-identity:local"},
        "identity": {"image": "agora-identity:local", "build": {"context": str(src / "contexts/identity/identity")}},
    }
    existing = {"postgres", "redpanda", "redis", "identity-migrate", "identity"}
    calls = []

    def fake_out(cmd, cwd=None):
        if cmd[:3] == ["git", "rev-parse", "origin/main"]:
            return "b" * 40 + "\n"
        if cmd[:3] == ["docker", "ps", "-a"]:
            return "\n".join(existing)
        if cmd[:2] == ["docker", "ps"]:
            return "\n".join(running)
        return ""

    def fake_run(cmd, cwd=None, check=True, capture=False, env=None):
        calls.append(cmd)
        rc = migrate_rc if "identity-migrate" in cmd else 0
        if check and rc:
            raise SystemExit(1)
        return types.SimpleNamespace(returncode=rc, stdout="", stderr="")

    def fake_build(st, svcs, owners):
        if build_fails:
            raise SystemExit("agora-env: failed: docker compose build")
        return []

    monkeypatch.setattr(core, "out", fake_out)
    monkeypatch.setattr(core, "run", fake_run)
    monkeypatch.setattr(builds, "export_main", lambda sha: src)
    monkeypatch.setattr(compose, "config", lambda s, o: services)
    monkeypatch.setattr(builds, "changed_files", lambda old, new: ["contexts/identity/identity/main.go"])
    monkeypatch.setattr(builds, "image_id", lambda ref: "sha256:x")
    monkeypatch.setattr(builds, "build", fake_build)
    monkeypatch.setattr(builds, "drop_unused", lambda ids: None)
    args = types.SimpleNamespace(ref="origin/main", since=None, overlay=None, services=None, dry_run=False)
    return args, calls, tmp_path / "main" / "state.json"


def test_promote_keeps_deployed_when_build_fails(monkeypatch, tmp_path):
    args, _, state = _promote_env(monkeypatch, tmp_path, running={"postgres", "redpanda", "redis"}, build_fails=True)
    with pytest.raises(SystemExit):
        ae.cmd_promote(args)
    assert json.loads(state.read_text())["deployed"] == "a" * 40


def test_promote_fails_and_keeps_deployed_when_a_migrate_fails(monkeypatch, tmp_path):
    args, _, state = _promote_env(monkeypatch, tmp_path, running={"postgres", "redpanda", "redis"}, migrate_rc=1)
    with pytest.raises(SystemExit) as e:
        ae.cmd_promote(args)
    assert "identity-migrate" in str(e.value)
    assert json.loads(state.read_text())["deployed"] == "a" * 40


def test_promote_refuses_when_infra_is_down(monkeypatch, tmp_path):
    args, calls, state = _promote_env(monkeypatch, tmp_path, running=set())
    with pytest.raises(SystemExit) as e:
        ae.cmd_promote(args)
    msg = str(e.value)
    assert "postgres" in msg and "redis" in msg and "redpanda" in msg and "start" in msg
    assert not any("identity-migrate" in c for c in calls)
    assert json.loads(state.read_text())["deployed"] == "a" * 40


def test_promote_records_deployed_on_success(monkeypatch, tmp_path):
    args, _, state = _promote_env(monkeypatch, tmp_path, running={"postgres", "redpanda", "redis", "identity"})
    ae.cmd_promote(args)
    assert json.loads(state.read_text())["deployed"] == "b" * 40


def test_merge_overlays_keeps_recorded_and_appends_new():
    assert compose.merge_overlays(None, None) == compose.default_overlays()
    prev = [*compose.default_overlays(), "e2e/compose/ga4-fixture.override.yaml"]
    got = compose.merge_overlays(prev, ["e2e/compose/ga4-relay-e2e.override.yaml", "e2e/compose/ga4-fixture.override.yaml"])
    assert got == [*prev, "e2e/compose/ga4-relay-e2e.override.yaml"]


def test_changed_builders_maps_files_to_build_dirs():
    files = ["contexts/growth/referral/internal/x.go", "docs/readme.md", "edge/gateway/main.go"]
    assert builds.changed_builders(SERVICES, "/r", files) == {"referral", "gateway"}
    assert builds.changed_builders(SERVICES, "/r", ["openspec/x.md"]) == set()


def test_changed_builders_rebuilds_proto_consumers_on_contract_change(tmp_path):
    contract = str(tmp_path / "contracts")
    services = {
        "order": {"image": "agora-order:local", "build": {"context": str(tmp_path / "contexts/ordering/order")}},
        "referral": {"image": "agora-referral:local", "build": {"context": str(tmp_path / "contexts/growth/referral")}},
        "ai": {
            "image": "agora-ai:local",
            "build": {"context": str(tmp_path / "contexts/ai/ai"), "additional_contexts": {"contract": contract}},
        },
        "finetune": {
            "image": "agora-finetune:local",
            "build": {"context": str(tmp_path / "contexts/ai/finetune"), "additional_contexts": {"modelregistry": str(tmp_path / "registry")}},
        },
    }
    got = builds.changed_builders(services, tmp_path, ["contracts/platform/order/v1/order.proto"])
    assert got == {"order", "referral", "ai"}


def _frontends(src):
    apps = {"buyer": "buyer", "seller": "seller", "admin": "admin"}
    return {n: {"image": f"{n}:local", "build": {"context": str(src), "dockerfile": f"apps/{d}/Dockerfile"}} for n, d in apps.items()}


@pytest.mark.parametrize("path", [
    "package.json",
    "package-lock.json",
    "packages/web/package.json",
    "packages/web/ui/src/Button.tsx",
    "packages/web/scripts/patch-next.mjs",
])
def test_changed_builders_rebuilds_every_frontend_on_a_shared_workspace_input(tmp_path, path):
    services = {**_frontends(tmp_path), "referral": {"image": "agora-referral:local", "build": {"context": str(tmp_path / "contexts/growth/referral")}}}
    assert builds.changed_builders(services, tmp_path, [path]) == set(_frontends(tmp_path))


def test_changed_builders_rebuilds_every_frontend_on_a_contract_change(tmp_path):
    services = {**_frontends(tmp_path), "referral": {"image": "agora-referral:local", "build": {"context": str(tmp_path / "contexts/growth/referral")}}}
    got = builds.changed_builders(services, tmp_path, ["contracts/platform/order/v1/order.proto"])
    assert got == {*_frontends(tmp_path), "referral"}


def test_changed_builders_keeps_app_and_unrelated_platform_changes_narrow(tmp_path):
    services = _frontends(tmp_path)
    assert builds.changed_builders(services, tmp_path, ["apps/seller/src/app/page.tsx"]) == {"seller"}
    assert builds.changed_builders(services, tmp_path, ["docs/frontend/gaps.md", "packages/web/template/package.json"]) == set()


def test_gen_stubs_installs_the_workspace_once_at_the_root(monkeypatch, tmp_path):
    calls = []
    app = tmp_path / "apps/buyer"
    (app / "node_modules" / ".vite").mkdir(parents=True)

    def fake_run(cmd, cwd=None, check=True, capture=False, env=None):
        calls.append((cmd[:2], Path(cwd), (env or {}).get("PATH", "")))
        if cmd[:2] == ["npm", "ci"]:
            (tmp_path / "node_modules" / ".bin").mkdir(parents=True)

    monkeypatch.setattr(core, "run", fake_run)
    builds.gen_stubs(tmp_path, "apps/buyer")
    builds.gen_stubs(tmp_path, "apps/buyer")
    contract = tmp_path / "packages" / "web" / "contract"
    assert [(c, d) for c, d, _ in calls] == [
        (["npm", "ci"], tmp_path), (["buf", "generate"], contract), (["buf", "generate"], contract)]
    assert calls[-1][2].split(":")[0] == str(tmp_path / "node_modules" / ".bin")


def test_preview_frontend_builds_from_the_repository_root(monkeypatch, tmp_path):
    calls = []
    monkeypatch.setattr(builds, "gen_stubs", lambda src, name: None)
    monkeypatch.setattr(builds, "image_id", lambda ref: None)
    monkeypatch.setattr(core, "run", lambda cmd, **kw: calls.append(cmd))
    assert preview.preview_frontend(tmp_path, "x1", "fe.local", "api.local") == "agora-buyer:x1-preview"
    cmd = calls[0]
    assert cmd[-1] == str(tmp_path)
    assert cmd[cmd.index("-f") + 1] == str(tmp_path / "apps/buyer" / "Dockerfile")


def test_one_per_image_prefers_the_service_named_like_its_dir():
    services = {
        "order": {"image": "agora-order:local", "build": {"context": "/r/contexts/ordering/order"}},
        "order-consumer": {"image": "agora-order:local", "build": {"context": "/r/contexts/ordering/order"}},
        "referral": SERVICES["referral"],
    }
    assert builds.one_per_image(services, {"order-consumer", "order", "referral"}, "/r") == ["order", "referral"]


def _plan_args(**kw):
    base = {"src": "/r", "services": None, "slices": None, "with_": None, "with_optional": False}
    return types.SimpleNamespace(**{**base, **kw})


def test_plan_builds_branch_changes_without_slices(monkeypatch):
    monkeypatch.setattr(compose, "config", lambda src, overlays: SERVICES)
    monkeypatch.setattr(builds, "branch_changed_files", lambda src: ["contexts/growth/referral/main.go"])
    _, _, owners, run_set = ae.cmd_plan(_plan_args())
    assert owners == ["referral"]
    assert {"referral", "gateway", "identity", "postgres"} <= set(run_set)


def test_plan_adds_explicit_services_to_branch_changes(monkeypatch):
    monkeypatch.setattr(compose, "config", lambda src, overlays: SERVICES)
    monkeypatch.setattr(builds, "branch_changed_files", lambda src: ["contexts/growth/referral/main.go"])
    _, _, owners, _ = ae.cmd_plan(_plan_args(services=["order"]))
    assert owners == ["order", "referral"]


def test_plan_without_changes_or_names_exits(monkeypatch):
    monkeypatch.setattr(compose, "config", lambda src, overlays: SERVICES)
    monkeypatch.setattr(builds, "branch_changed_files", lambda src: [])
    with pytest.raises(SystemExit):
        ae.cmd_plan(_plan_args())


def test_a_preview_gets_no_setting_that_needs_a_service_it_does_not_deploy(monkeypatch, tmp_path):
    monkeypatch.setattr(core, "unit_map", LOAD_MAP)
    monkeypatch.setattr(state, "STATE_ROOT", tmp_path)
    monkeypatch.setattr(preview, "ensure_cluster", lambda: None)
    monkeypatch.setattr(builds, "branch_changed_files", lambda src: [])
    monkeypatch.setattr(builds, "image_id", lambda ref: None)
    monkeypatch.setattr(preview, "push_image", lambda ref, repo: "sha-1")
    monkeypatch.setattr(preview, "wait_apps", lambda *a: True)
    monkeypatch.setattr(preview, "preview_secrets", lambda env, services: None)
    written = {}
    monkeypatch.setattr(preview, "gitea_write", lambda env, files: written.update(files))
    base = compose.config(core.REPO, [])
    chart = {p.stem: yaml.safe_load(p.read_text()).get("env") or {} for p in (core.REPO / core.unit_map().path("gitops") / "services").glob("*.yaml")}
    backends = sorted(n for n in set(chart) & set(base) if not core.is_frontend(n))
    ae.cmd_preview_up(_plan_args(env="x1", src=str(core.REPO), services=backends, ui=False, timeout=1))
    env = {n: written[f"{n}.yaml"]["env"] for n in backends}
    absent = set(compose.config(core.REPO, compose.default_overlays())) - set(chart) - set(preview.INFRA_FILES)
    own = {n: {**chart[n], **(base[n].get("environment") or {})} for n in backends}
    wrong = [f"{n}.{k}={v}" for n in backends for k, v in env[n].items()
             if v != preview.k8s_value(own[n].get(k), "", "")
             and any(re.search(rf"(?<![\w.-]){re.escape(h)}(?=[:/,]|$)", v) for h in absent)]
    assert wrong == []
    assert env["ai"]["CHAT_BACKEND"] == "mock"
    assert env["order"]["PAYMENT_DEADLINE"] == "45s"
    assert env["payment"]["PAYOUT_HOLD_WINDOW"] == "20s"


def test_a_preview_migrates_with_its_own_image_and_credential(monkeypatch, tmp_path):
    steps, pushed, written = [], [], {}
    monkeypatch.setattr(core, "unit_map", LOAD_MAP)
    monkeypatch.setattr(state, "STATE_ROOT", tmp_path)
    monkeypatch.setattr(preview, "ensure_cluster", lambda: steps.append("cluster"))
    monkeypatch.setattr(builds, "branch_changed_files", lambda src: [])
    monkeypatch.setattr(builds, "image_id", lambda ref: None)
    monkeypatch.setattr(preview, "push_image", lambda ref, repo: pushed.append((ref, repo)) or f"sha-{repo}")
    monkeypatch.setattr(preview, "wait_apps", lambda *a: True)
    monkeypatch.setattr(preview, "gitea_write", lambda env, files: steps.append("gitea") or written.update(files))
    real = core.run

    def fake_run(cmd, **kw):
        if cmd[0] == "bash":
            assert cmd[1] == str(core.REPO / "infra/cluster/db-secrets.sh")
            return steps.append(cmd[2:])
        return real(cmd, **kw)

    monkeypatch.setattr(core, "run", fake_run)
    ae.cmd_preview_up(_plan_args(env="x1", src=str(core.REPO), services=["promotion", "referral"], ui=False, timeout=1))
    with_db = sorted(s["name"] for s in written["env.yaml"]["services"] if core.unit_map().by_name(s["name"]).db)
    assert {"promotion", "referral"} <= set(with_db)
    assert steps == ["cluster", ["e2e-x1", *with_db], "gitea"]
    assert "DATABASE_URL" not in json.dumps(written)
    assert "postgres://" not in json.dumps(written)
    for name in ("promotion", "referral"):
        doc = written[f"{name}.yaml"]
        assert doc["migrate"] == {"tag": "sha-agora-growth-migrations"}
        assert doc["secrets"] == {"enabled": True}
        assert doc["env"]["ERASURE_TOMBSTONE_SECRET"]
    assert written["gateway.yaml"]["secrets"] == {"enabled": False}
    assert "migrate" not in written["gateway.yaml"]
    assert pushed.count(("agora-growth-migrations:local", "agora-growth-migrations")) == 1


def _up_env(monkeypatch, tmp_path, prev, services=SERVICES, seed_ok=True):
    monkeypatch.setattr(state, "STATE_ROOT", tmp_path)
    if prev is not None:
        (tmp_path / "feat").mkdir()
        (tmp_path / "feat" / "state.json").write_text(json.dumps(prev))
    seen = {"config": [], "seeded": 0}

    def fake_config(src, overlays):
        seen["config"].append(list(overlays))
        return services

    def fake_seed(st):
        seen["seeded"] += 1
        return "run1" if seed_ok else None

    monkeypatch.setattr(compose, "config", fake_config)
    monkeypatch.setattr(builds, "branch_changed_files", lambda src: ["contexts/growth/referral/main.go"])
    monkeypatch.setattr(core, "out", lambda cmd, cwd=None: "feat\n")
    monkeypatch.setattr(ports, "listening_ports", lambda: set())
    monkeypatch.setattr(compose, "compose", lambda st, *a, **kw: types.SimpleNamespace(returncode=0, stdout=""))
    monkeypatch.setattr(builds, "check_images", lambda *a: None)
    monkeypatch.setattr(builds, "build", lambda st, svcs, owners: [])
    monkeypatch.setattr(builds, "drop_unused", lambda ids: None)
    monkeypatch.setattr(seed, "seed_recsys", fake_seed)
    return seen


def _up_args(**kw):
    base = {"env": "feat", "src": "/r", "services": None, "slices": None, "with_": None, "with_optional": False,
            "branch": None, "overlay": None, "no_build": False, "seed_wait": 0, "force": False}
    return types.SimpleNamespace(**{**base, **kw})


def test_up_keeps_recorded_overlays_and_adds_new_ones(monkeypatch, tmp_path):
    extra = "e2e/compose/ga4-fixture.override.yaml"
    prev = {"env": "feat", "slot": 3, "owners": [], "services": [], "overlays": [*compose.default_overlays(), extra]}
    seen = _up_env(monkeypatch, tmp_path, prev)
    ae.cmd_up(_up_args(overlay=["e2e/compose/ga4-relay-e2e.override.yaml"]))
    st = json.loads((tmp_path / "feat" / "state.json").read_text())
    assert st["overlays"] == [*compose.default_overlays(), extra, "e2e/compose/ga4-relay-e2e.override.yaml"]
    assert seen["config"] == [st["overlays"]]
    assert st["owners"] == ["referral"]


def test_up_seeds_recsys_once_when_recsys_is_in_the_env(monkeypatch, tmp_path):
    services = {**SERVICES, "recsys": {"image": "agora-recsys:local", "build": {"context": "/r/contexts/ai/recsys"},
                                                 "depends_on": {"redis": {}}},
                "redis": {"image": "redis:7"}, "analytics": {"image": "agora-analytics:local"}}
    seen = _up_env(monkeypatch, tmp_path, None, services)
    ae.cmd_up(_up_args(services=["recsys"], with_=["analytics"]))
    assert seen["seeded"] == 1
    assert json.loads((tmp_path / "feat" / "state.json").read_text())["recsys_seeded"] == "run1"
    ae.cmd_up(_up_args(services=["recsys"], with_=["analytics"]))
    assert seen["seeded"] == 1


def test_up_does_not_wait_for_an_export_that_no_service_writes(monkeypatch, tmp_path):
    services = {**SERVICES, "recsys": {"image": "agora-recsys:local", "build": {"context": "/r/contexts/ai/recsys"}}}
    seen = _up_env(monkeypatch, tmp_path, None, services)
    monkeypatch.setattr(seed, "wait_recsys_export", lambda *a: pytest.fail("waited"))
    ae.cmd_up(_up_args(services=["recsys"], seed_wait=420))
    assert seen["seeded"] == 0


def test_up_without_recsys_does_not_seed(monkeypatch, tmp_path):
    seen = _up_env(monkeypatch, tmp_path, None)
    ae.cmd_up(_up_args())
    assert seen["seeded"] == 0


def test_recsys_seed_uses_published_listings_first_and_pads_with_stable_synthetic_ids():
    n = seed.RECSYS_SEED_CLUSTERS * seed.RECSYS_SEED_ITEMS
    real = [f"l{i}" for i in range(n + 5)]
    assert seed.recsys_seed_listings(real) == real[:n]
    few = seed.recsys_seed_listings(real[:3])
    assert len(few) == n and len(set(few)) == n and few[:3] == real[:3]
    synthetic = seed.recsys_seed_listings([])
    assert few[3:] == synthetic[:n - 3] and not set(synthetic) & set(real)


def test_recsys_seed_beacons_give_each_cluster_its_own_items():
    listings = seed.recsys_seed_listings([])
    beacons = seed.recsys_seed_beacons(listings, "r1")
    by_user = {}
    for b in beacons:
        assert b["type"] in {"view", "click", "add_to_cart"} and b["anonymousId"].startswith("envseed-r1-")
        by_user.setdefault(b["anonymousId"], set()).add(b["listingId"])
    assert len(by_user) == seed.RECSYS_SEED_USERS
    assert all(len(v) == seed.RECSYS_SEED_PER_USER for v in by_user.values())
    clusters = {}
    for anon, items in by_user.items():
        clusters.setdefault(int(anon.rsplit("-", 1)[1]) % seed.RECSYS_SEED_CLUSTERS, set()).update(items)
    sets = list(clusters.values())
    assert all(not (a & b) for i, a in enumerate(sets) for b in sets[i + 1:])
    assert len({frozenset(v) for v in by_user.values()}) > seed.RECSYS_SEED_CLUSTERS


def test_recsys_seed_lists_far_more_items_than_top_n_so_lists_can_differ():
    assert seed.RECSYS_SEED_CLUSTERS * seed.RECSYS_SEED_ITEMS >= 4 * 50
    beacons = seed.recsys_seed_beacons(seed.recsys_seed_listings([]), "r1")
    assert len({b["listingId"] for b in beacons}) == seed.RECSYS_SEED_CLUSTERS * seed.RECSYS_SEED_ITEMS


def test_recsys_seed_rounds_give_each_visitor_one_new_item_per_round():
    rounds = seed.recsys_seed_rounds(seed.recsys_seed_listings([]), "r1")
    assert len(rounds) == seed.RECSYS_SEED_PER_USER
    first_round = {}
    for n, r in enumerate(rounds):
        per_user = {}
        for b in r:
            per_user.setdefault(b["anonymousId"], set()).add(b["listingId"])
        assert len(per_user) == seed.RECSYS_SEED_USERS and all(len(v) == 1 for v in per_user.values())
        for anon, items in per_user.items():
            (lid,) = items
            assert (anon, lid) not in first_round
            first_round[(anon, lid)] = n


def test_seed_recsys_pauses_between_rounds_so_server_timestamps_order_items(monkeypatch):
    posts, sleeps = [], []
    monkeypatch.setattr(core, "wait_http", lambda url, timeout=120: True)
    monkeypatch.setattr(compose, "compose", lambda st, *a, **kw: types.SimpleNamespace(returncode=1, stdout=""))
    monkeypatch.setattr(seed, "post_track", lambda url, b: posts.append((len(sleeps), b)) or len(b))
    monkeypatch.setattr(core.time, "sleep", lambda s: sleeps.append(s))
    run_id = seed.seed_recsys({"ports": {"8080": 38080}})
    assert run_id and len(sleeps) == seed.RECSYS_SEED_PER_USER - 1 and min(sleeps) >= 1
    assert all(len(b) <= 100 for _, b in posts)
    seen_at = {}
    for gap, batch in posts:
        for b in batch:
            seen_at.setdefault(b["anonymousId"], {}).setdefault(b["listingId"], gap)
    assert all(sorted(v.values()) == list(range(seed.RECSYS_SEED_PER_USER)) for v in seen_at.values())


def test_seed_recsys_reads_the_listings_as_the_role_of_the_service(monkeypatch):
    calls = []
    monkeypatch.setattr(core, "wait_http", lambda url, timeout=120: True)
    monkeypatch.setattr(compose, "compose", lambda st, *a, **kw: calls.append(a) or types.SimpleNamespace(returncode=1, stdout=""))
    monkeypatch.setattr(seed, "RECSYS_SEED_ROUND_GAP", 0)
    monkeypatch.setattr(seed, "post_track", lambda url, beacons: len(beacons))
    seed.seed_recsys({"env": "feat", "ports": {}})
    assert calls[0][:8] == ("exec", "-T", "postgres", "psql", "-U", "listing_app", "-d", "listing_db")


def test_up_waits_for_the_export_after_seeding(monkeypatch, tmp_path):
    services = {**SERVICES, "recsys": {"image": "agora-recsys:local", "build": {"context": "/r/contexts/ai/recsys"}}, "analytics": {"image": "agora-analytics:local"}}
    _up_env(monkeypatch, tmp_path, None, services)
    waited = []
    monkeypatch.setattr(seed, "wait_recsys_export", lambda st, svcs, run_id, timeout: waited.append((run_id, timeout)) or True)
    ae.cmd_up(_up_args(services=["recsys"], with_=["analytics"], seed_wait=420))
    assert waited == [("run1", 420)]


def test_wait_recsys_export_polls_until_every_seeded_visitor_is_exported(monkeypatch):
    counts = iter([None, 3, seed.RECSYS_SEED_USERS])
    monkeypatch.setattr(seed, "seeded_in_export", lambda st, svcs, run_id: next(counts))
    monkeypatch.setattr(core.time, "sleep", lambda s: None)
    assert seed.wait_recsys_export({"env": "feat", "project": "feat"}, {}, "r1", timeout=60, poll=0) is True


def test_wait_recsys_export_gives_up_after_the_timeout(monkeypatch):
    monkeypatch.setattr(seed, "seeded_in_export", lambda st, svcs, run_id: 0)
    assert seed.wait_recsys_export({"env": "feat", "project": "feat"}, {}, "r1", timeout=0, poll=0) is False


EXPORT_SERVICES = {
    **SERVICES,
    "minio": {"image": "minio/minio", "ports": [{"published": "9000", "target": 9000}]},
    "flipt": {"image": "flipt/flipt"},
    "verification": {"image": "agora-verification:local"},
    "seller": {"image": "agora-seller:local"},
}


def test_feature_env_exports_env_minio_redis_and_containers(monkeypatch, tmp_path):
    monkeypatch.setattr(compose, "config", lambda src, overlays: EXPORT_SERVICES)
    monkeypatch.setattr(state, "state_dir", lambda e: tmp_path / e)
    ports = {"9000": 39000, "6379": 36379, "50059": 50159, "9200": 39200, "18100": 48100, "18110": 48110}
    e = e2e.e2e_exports({"env": "q7", "project": "q7", "src": str(tmp_path), "ports": ports, "owners": []})
    assert e["KYC_S3_ENDPOINT"] == "http://localhost:39000"
    assert e["AUE_REDIS_PORT"] == "36379"
    assert e["GA4_RELAY_GRPC_ADDR"] == "localhost:50159"
    assert e["SEARCH_BOOT_OPENSEARCH_URL"] == "http://host.docker.internal:39200"
    assert e["MODELSERVE_URL"] == "http://localhost:48100" and e["TEI_FAKE_URL"] == "http://localhost:48110"
    for k in ("KYC_POSTGRES_CONTAINER", "BCO_POSTGRES_CONTAINER", "BDL_POSTGRES_CONTAINER"):
        assert e[k] == "q7-postgres-1"
    assert e["KYC_MINIO_CONTAINER"] == "q7-minio-1"
    assert e["FLIPT_CONTAINER"] == "q7-flipt-1"
    assert e["VERIFICATION_CONTAINER"] == "q7-verification-1"
    assert e["SELLER_CONTAINER"] == "q7-seller-1"
    assert e["ORDER_CONTAINER"] == "q7-order-1"


def test_feature_env_exports_the_images_of_the_boot_guard_and_the_forecast_job(monkeypatch, tmp_path):
    services = {**EXPORT_SERVICES, "forecast": {"image": "agora-forecast:local"}}
    monkeypatch.setattr(compose, "config", lambda src, overlays: services)
    monkeypatch.setattr(state, "state_dir", lambda e: tmp_path / e)
    e = e2e.e2e_exports({"env": "q7", "project": "q7", "src": str(tmp_path), "ports": {}, "owners": ["order", "forecast"]})
    assert e["ORDER_BOOT_IMAGE"] == "agora-order:q7"
    assert e["FORECAST_IMAGE"] == "agora-forecast:q7"


def test_feature_env_exports_the_eval_dashboard_and_indexer_endpoints(monkeypatch, tmp_path):
    ports = {"3003": 33003, "3030": 33030, "50067": 50167, "18067": 48067}
    e = _exports(monkeypatch, tmp_path, "q7", ports)
    assert e["GRAFANA_URL"] == "http://localhost:33003"
    assert e["LANGFUSE_URL"] == "http://localhost:33030"
    assert e["EVAL_GRPC_ADDR"] == "127.0.0.1:50167"
    assert e["EVAL_METRICS_URL"] == "http://127.0.0.1:48067/metrics"
    assert e["EVAL_HEALTH_URL"] == "http://127.0.0.1:48067/healthz"
    assert e["EVAL_CONTAINER"] == "q7-eval-1"
    assert e["SEARCH_INDEXER_CONTAINER"] == "q7-search-indexer-1"
    assert e["GRAFANA_CONTAINER"] == "q7-grafana-1"


def test_the_tests_get_the_windows_of_the_services_and_a_stated_model(monkeypatch, tmp_path):
    services = {**EXPORT_SERVICES, "order": {"image": "agora-order:local", "environment": {"RETURN_WINDOW": "20s"}},
                "identity": {"image": "agora-identity:local", "environment": {"ACCOUNT_DELETION_CANCEL_WINDOW": "60s", "ACCOUNT_ERASURE_SWEEP_INTERVAL": "10s"}},
                "payment": {"image": "agora-payment:local", "environment": None}}
    monkeypatch.setattr(compose, "config", lambda src, overlays: services)
    monkeypatch.setattr(state, "state_dir", lambda e: tmp_path / e)
    monkeypatch.delenv("RECOMMENDATIONS_TRAINED", raising=False)
    st = {"env": "q7", "project": "q7", "src": str(tmp_path), "ports": {}, "owners": []}
    e = e2e.e2e_exports(st)
    assert (e["RETURN_WINDOW"], e["ACCOUNT_DELETION_CANCEL_WINDOW"], e["ACCOUNT_ERASURE_SWEEP_INTERVAL"]) == ("20s", "60s", "10s")
    assert "PAYOUT_HOLD_WINDOW" not in e and "REFERRAL_RELEASE_SWEEP_INTERVAL" not in e
    assert e["RECOMMENDATIONS_TRAINED"] == "false"
    monkeypatch.setenv("RECOMMENDATIONS_TRAINED", "true")
    assert e2e.e2e_exports(st)["RECOMMENDATIONS_TRAINED"] == "true"


def test_main_env_exports_the_agora_containers_and_default_ports(monkeypatch, tmp_path):
    monkeypatch.setattr(compose, "config", lambda src, overlays: EXPORT_SERVICES)
    monkeypatch.setattr(state, "state_dir", lambda e: tmp_path / e)
    e = e2e.e2e_exports({"env": core.MAIN, "project": core.MAIN_PROJECT, "src": str(tmp_path), "ports": {}, "owners": []})
    assert e["KYC_S3_ENDPOINT"] == "http://localhost:9000" and e["AUE_REDIS_PORT"] == "6379"
    assert e["KYC_MINIO_CONTAINER"] == "agora-minio-1"
    assert e["VERIFICATION_CONTAINER"] == "agora-verification-1"
    assert e["SELLER_CONTAINER"] == "agora-seller-1"


def test_closure_starts_the_service_publishing_a_localhost_port_named_by_env_or_code_defaults():
    services = {
        **SERVICES,
        "minio": {"image": "minio/minio", "ports": [{"published": "9000", "target": 9000}]},
        "minio-init": {"image": "minio/mc", "depends_on": {"minio": {}}},
        "listing": {"image": "agora-listing:local", "environment": {"ENV": "local"}},
        "buyer": {"image": "agora-buyer:local", "environment": {"NEXT_PUBLIC_GATEWAY_URL": "http://localhost:8080"}},
    }
    assert {"minio", "minio-init"} <= compose.closure(services, {"listing"})
    assert "gateway" in compose.closure(services, {"buyer"})
    assert "minio" not in compose.closure(services, {"gateway"})


def test_the_buyer_address_in_mails_follows_the_env_ports_without_starting_the_buyer():
    services = {
        **SERVICES,
        "buyer": {"image": "agora-buyer:local", "ports": [{"published": "3000", "target": 3000}]},
        "notification": {"image": "agora-notification:local", "environment": {"MOCK_DATA": "mail"}},
    }
    ov = compose.make_override("q7", services, [], ports.port_map(services, 0))["services"]
    assert ov["notification"]["environment"] == {"BUYER_APP_URL": f"http://localhost:{ports.feature_port(3000, 0)}"}
    assert compose.closure(services, {"notification"}) == {"notification"}


def test_override_points_listing_code_default_storage_at_env_minio():
    services = {
        "minio": {"image": "minio/minio", "ports": [{"published": "9000", "target": 9000}]},
        "listing": {"image": "agora-listing:local", "environment": {"ENV": "local"}},
    }
    ov = compose.make_override("q7", services, [], ports.port_map(services, 0))["services"]
    assert ov["listing"]["environment"] == {
        "STORAGE_ENDPOINT": f"localhost:{ports.feature_port(9000, 0)}", "STORAGE_PUBLIC_BASE_URL": f"http://localhost:{ports.feature_port(9000, 0)}/listing-images"}
    declared = {**services, "listing": {**services["listing"], "environment": {"STORAGE_ENDPOINT": "minio:9000"}}}
    ov2 = compose.make_override("q7", declared, [], ports.port_map(declared, 0))["services"]
    assert ov2["listing"]["environment"] == {"STORAGE_PUBLIC_BASE_URL": f"http://localhost:{ports.feature_port(9000, 0)}/listing-images"}


def test_override_points_rpk_at_the_internal_listener():
    ov = compose.make_override("q7", SERVICES, [], ports.port_map(SERVICES, 0))["services"]
    assert ov["redpanda"]["environment"]["RPK_BROKERS"] == "127.0.0.1:9092"


def test_env_images_include_names_with_digits(monkeypatch):
    listing = "e2e:q7\nagora-identity:q7\nagora-identity:local\nredis:q7\nagora-recsys:q7\n"
    monkeypatch.setattr(core, "out", lambda cmd, cwd=None: listing)
    assert builds.env_images("q7") == ["agora-identity:q7", "agora-recsys:q7"]


def test_with_is_repeatable_and_accepts_commas():
    a = ae.parser().parse_args(["plan", "--with", "a,b", "--with", "c"])
    assert a.with_ == ["a", "b", "c"]
    assert ae.parser().parse_args(["up", "x", "--with", "redis"]).with_ == ["redis"]
    assert ae.parser().parse_args(["plan"]).with_ is None


def test_resolve_builders_reads_build_dirs_from_the_src_tree():
    services = {"nightly": {"image": "agora-forecast:local", "build": {"context": "/w/contexts/analytics/forecast"}}}
    assert builds.resolve_builders(services, ["forecast"], "/w") == ["nightly"]
    with pytest.raises(SystemExit):
        builds.resolve_builders(services, ["forecast"], "/elsewhere")


def test_plan_resolves_slice_owners_against_src(monkeypatch, tmp_path):
    services = {**SERVICES, "forecast": {"image": "agora-forecast:local", "build": {"context": "/w/contexts/analytics/forecast"}}}
    monkeypatch.setattr(compose, "config", lambda src, overlays: services)
    monkeypatch.setattr(builds, "branch_changed_files", lambda src: [])
    _, _, owners, _ = ae.cmd_plan(_plan_args(src="/w", services=["forecast"]))
    assert owners == ["forecast"]


def test_e2e_paths_accept_repo_relative_test_paths():
    got = e2e.e2e_paths(["e2e/tests/e2e/x.py::t", "tests/e2e/y.py", "-k", "z"])
    assert got == ["tests/e2e/x.py::t", "tests/e2e/y.py", "-k", "z"]


def _slices(tmp_path, slices, docs=None):
    p = tmp_path / "slices.yaml"
    p.write_text(yaml.dump({"slices": slices}))
    for cid, text in (docs or {}).items():
        d = tmp_path / "openspec" / "changes" / cid / "specs" / "x"
        d.mkdir(parents=True)
        (d / "spec.md").write_text(text)
    return p


def test_slice_extras_add_recsys_for_a_recsys_owned_slice(tmp_path):
    p = _slices(tmp_path, [{"id": "a", "owner": "recsys"}])
    assert builds.slice_extras(p, tmp_path) == {"recsys", "mlflow"}


def test_slice_extras_add_recsys_when_a_slice_e2e_touches_rgp(tmp_path):
    doc = "- **VERIFIED BY**: `e2e/tests/e2e/step_definitions/test_rgp_generation_publish.py`\n"
    p = _slices(tmp_path, [{"id": "b", "owner": "ai"}], {"b": doc})
    assert builds.slice_extras(p, tmp_path) == {"recsys", "mlflow"}


def test_slice_extras_add_recsys_for_a_recsys_slice_id(tmp_path):
    p = _slices(tmp_path, [{"id": "recsys-cart-cross-sell", "owner": "ai"}])
    assert builds.slice_extras(p, tmp_path) == {"recsys", "mlflow"}


def test_slice_extras_add_nothing_for_unrelated_slices(tmp_path):
    doc = "- **VERIFIED BY**: `e2e/tests/e2e/features/order/checkout.feature`\n"
    p = _slices(tmp_path, [{"id": "c", "owner": "order"}], {"c": doc})
    assert builds.slice_extras(p, tmp_path) == set()


def test_plan_runs_recsys_services_for_recsys_e2e_slices_and_keeps_with(monkeypatch, tmp_path):
    services = {
        **SERVICES,
        "minio": {"image": "minio/minio"},
        "minio-init": {"image": "minio/mc", "depends_on": {"minio": {}}},
        "mlflow": {"image": "mlflow", "depends_on": {"minio": {}}},
        "recsys": {"image": "agora-recsys:local", "build": {"context": f"{tmp_path}/contexts/ai/recsys"},
                            "environment": {"MLFLOW_TRACKING_URI": "http://mlflow:5050"}},
    }
    monkeypatch.setattr(compose, "config", lambda src, overlays: services)
    monkeypatch.setattr(builds, "branch_changed_files", lambda src: [])
    doc = "`e2e/tests/e2e/step_definitions/test_rgp_generation_publish.py`\n"
    p = _slices(tmp_path, [{"id": "b", "owner": "referral"}], {"b": doc})
    _, _, owners, run_set = ae.cmd_plan(_plan_args(src=str(tmp_path), slices=str(p), with_=["order"]))
    assert "recsys" not in owners
    assert {"recsys", "mlflow", "minio", "minio-init", "order"} <= set(run_set)


def test_compose_up_retries_once_after_a_failed_first_up(monkeypatch):
    codes = iter([1, 0])
    calls = []

    def fake_compose(st, *a, check=True, **kw):
        calls.append((a, check))
        return types.SimpleNamespace(returncode=next(codes), stdout="")

    monkeypatch.setattr(compose, "compose", fake_compose)
    monkeypatch.setattr(core.time, "sleep", lambda s: None)
    compose.compose_up({"env": "feat"}, ["postgres", "referral-migrate"])
    assert calls == [(("up", "-d", "--no-build", "postgres", "referral-migrate"), False),
                     (("up", "-d", "--no-build", "postgres", "referral-migrate"), True)]


def test_compose_up_does_not_retry_a_successful_up(monkeypatch):
    calls = []
    monkeypatch.setattr(compose, "compose", lambda st, *a, **kw: calls.append(a) or types.SimpleNamespace(returncode=0, stdout=""))
    compose.compose_up({"env": "feat"}, ["postgres"])
    assert len(calls) == 1


@pytest.mark.parametrize("path", [
    "packages/go/pkg/outbox/relayer.go",
    "contracts/platform/order/v1/order.proto",
    "go.mod",
    "go.sum",
    "infra/docker/go.Dockerfile",
    "infra/docker/go.Dockerfile.dockerignore",
])
def test_changed_builders_rebuilds_every_go_image_on_a_shared_go_input(tmp_path, path):
    root = str(tmp_path)
    services = {
        "order": {"image": "agora-order:local", "build": {"context": root, "dockerfile": "infra/docker/go.Dockerfile", "args": {"UNIT": "contexts/ordering/order"}}},
        "gateway": {"image": "agora-gateway:local", "build": {"context": root, "dockerfile": "infra/docker/go.Dockerfile", "args": {"UNIT": "edge/gateway"}}},
        "analytics": {"image": "agora-analytics:local", "build": {"context": root, "dockerfile": "contexts/analytics/analytics/Dockerfile"}},
        "forecast": {"image": "agora-forecast:local", "build": {"context": str(tmp_path / "contexts/analytics/forecast")}},
    }
    assert builds.changed_builders(services, tmp_path, [path]) == {"order", "gateway", "analytics"}


def test_changed_builders_rebuilds_the_images_that_copy_the_shared_python_package(tmp_path):
    names = ("recsys", "forecast")
    services = {n: {"image": f"{n}:local", "build": {"context": str(tmp_path), "dockerfile": f"{core.unit_map().path(n)}/Dockerfile"}} for n in names}
    assert builds.changed_builders(services, tmp_path, ["packages/python/modelregistry/src/x.py"]) == {"recsys"}


def test_a_shared_dockerfile_builds_the_unit_named_by_its_argument():
    svc = {"build": {"context": "/r", "dockerfile": "infra/docker/go.Dockerfile", "args": {"UNIT": "contexts/ordering/order"}}}
    assert compose.build_dir("/r", svc) == "contexts/ordering/order"


def test_a_moved_and_renamed_unit_is_still_found(monkeypatch, tmp_path):
    services = {
        **SERVICES,
        "payment": {"image": "agora-payment:local", "build": {"context": "/r/contexts/payment/payment"}},
        "payment-migrate": {"image": "agora-payment:local"},
    }
    monkeypatch.setattr(compose, "config", lambda src, overlays: services)
    monkeypatch.setattr(state, "state_dir", lambda e: tmp_path / e)
    assert builds.changed_builders(services, "/r", ["contexts/payment/payment/main.go"]) == {"payment"}
    assert builds.resolve_builders(services, ["payment"], "/r") == ["payment"]
    assert builds.one_per_image(services, {"payment"}, "/r") == ["payment"]
    e = e2e.e2e_exports({"env": "q7", "project": "q7", "src": str(tmp_path), "ports": {}, "owners": ["payment"]})
    assert e["PAYMENT_CONTAINER"] == "q7-payment-1"
    assert e["PLP_PAYMENT_IMAGE"] == "agora-payment:q7"
    monkeypatch.setattr(core, "out", lambda cmd, cwd=None: "agora-payment:q7\nagora-identity:q7\npostgres:q7\n")
    assert builds.env_images("q7") == ["agora-identity:q7", "agora-payment:q7"]


def test_every_name_the_tool_asks_for_is_a_unit_of_the_real_map():
    real = core.units.load(core.REPO)
    names = {"gateway", "recsys", "contracts", "e2e", "gitops", *compose.FRONTEND_ARGS, *compose.FRONTEND_ORIGINS, *compose.CODE_DEFAULTS,
             *e2e.E2E_CONTAINERS.values(), *e2e.E2E_IMAGES.values()}
    assert not [n for n in names if real.find(n) is None]
    assert real.path("web-contract") and real.path("cluster")


def test_a_unit_moved_without_the_map_stops_the_tool(tmp_path):
    (tmp_path / "units.yaml").write_text(
        "contexts: {}\noutside: [contracts]\nunits:\n  contracts: {path: contracts, kind: contract, cluster: none}\n"
        "shared: {}\ninputs: {}\nother: []\n")
    with pytest.raises(SystemExit) as e:
        LOAD_MAP(tmp_path)
    assert "no contracts/ directory" in str(e.value)


def test_a_tree_without_a_map_stops_the_tool(tmp_path):
    with pytest.raises(SystemExit) as e:
        LOAD_MAP(tmp_path)
    assert "units.yaml" in str(e.value)


@pytest.mark.parametrize("name", ["main", "agora"])
def test_a_feature_env_cannot_take_the_name_of_the_main_env(name):
    with pytest.raises(SystemExit, match="main env"):
        ae.cmd_up(_up_args(env=name))


def test_overlay_marks_name_the_override_files_of_the_e2e_unit():
    marks = e2e.overlay_marks(core.REPO)
    assert marks["overlay_eval_labeling"] == "e2e/compose/eval-labeling.override.yaml"
    assert all((core.REPO / p).is_file() for p in marks.values())


def test_every_overlay_tag_in_a_feature_names_an_override_file():
    features = core.REPO / core.units.load(core.REPO).path("e2e") / "tests" / "e2e" / "features"
    used = {t for f in features.rglob("*.feature") for t in re.findall(r"@(overlay_\w+)", f.read_text())}
    assert used and used <= set(e2e.overlay_marks(core.REPO))


def test_split_marker_takes_the_expression_out_of_the_arguments():
    assert e2e.split_marker(["tests/e2e", "-m", "not langfuse", "-k", "x"]) == (["tests/e2e", "-k", "x"], "not langfuse")
    assert e2e.both("a or b", "c") == "(a or b) and (c)"
    assert e2e.both("", "c") == "c"


def test_overlays_on_the_same_service_run_in_separate_stages():
    got = e2e.overlay_stages({"a": {"identity"}, "b": {"order"}, "c": {"identity"}})
    assert [list(s) for s in got] == [["a", "b"], ["c"]]


SLEPT = []


def _overlay_run(monkeypatch, tmp_path, needed, codes=None):
    monkeypatch.setattr(core.time, "sleep", lambda s: SLEPT.append(s))
    root = tmp_path / "e2e" / "compose"
    root.mkdir(parents=True)
    for name, service in {"account-deletion": "identity", "referral-reward": "order"}.items():
        (root / f"{name}.override.yaml").write_text(f"services:\n  {service}: {{}}\n")
    files = {m: f"e2e/compose/{n}.override.yaml" for m, n in {"overlay_account_deletion": "account-deletion", "overlay_referral_reward": "referral-reward"}.items()}
    log = []

    def pytest_run(st, wt, args, quiet=False, extra=None):
        if "--collect-only" in args:
            return 0 if any(args[-1].endswith(m + ")") for m in needed.split()) else e2e.NO_TESTS
        log.append(("pytest", args[-1], len(st["overlays"]), *([extra] if extra else [])))
        return (codes or {}).get(len(log), 0)

    monkeypatch.setattr(e2e, "overlay_marks", lambda src: files)
    monkeypatch.setattr(e2e, "run_pytest", pytest_run)
    up = {"identity", "order"}

    def fake_compose(st, *a, **kw):
        if "up" in a:
            up.update(a[a.index("--wait") + 1:])
        if a[0] != "ps":
            log.append(("compose", a))
        return types.SimpleNamespace(returncode=0, stdout="\n".join(up))

    monkeypatch.setattr(compose, "compose", fake_compose)
    monkeypatch.setattr(e2e, "next_dev", lambda st, wt: contextlib.nullcontext("http://localhost:4100"))
    monkeypatch.setattr(e2e, "recreate", lambda st, services: log.append(("recreate", services, len(st["overlays"]))))
    st = {"env": "feat", "src": str(tmp_path), "overlays": ["e2e/compose/standing.yaml"]}
    return e2e.e2e_with_overlays(st, tmp_path, ["tests/e2e", "-m", "not langfuse"]), log


def test_overlay_scenarios_run_on_the_recreated_service_which_is_then_restored(monkeypatch, tmp_path):
    code, log = _overlay_run(monkeypatch, tmp_path, "overlay_account_deletion")
    assert code == 0
    assert log == [
        ("pytest", "(not langfuse) and (not (overlay_account_deletion or overlay_referral_reward or needs_next_dev))", 1),
        ("recreate", ["identity"], 2),
        ("pytest", "(not langfuse) and (overlay_account_deletion)", 2),
        ("recreate", ["identity"], 1),
    ]


def test_the_callers_of_a_restored_service_get_time_to_reconnect(monkeypatch, tmp_path):
    SLEPT.clear()
    _overlay_run(monkeypatch, tmp_path, "overlay_account_deletion")
    assert SLEPT == [e2e.RECONNECT_WAIT]
    SLEPT.clear()
    _overlay_run(monkeypatch, tmp_path / "none", "")
    assert SLEPT == []


def test_an_overlay_failure_fails_the_run(monkeypatch, tmp_path):
    code, _ = _overlay_run(monkeypatch, tmp_path, "overlay_referral_reward", codes={3: 1})
    assert code == 1


def test_a_scenario_that_needs_langfuse_gets_the_profile_which_is_stopped_after(monkeypatch, tmp_path):
    _, log = _overlay_run(monkeypatch, tmp_path, "overlay_account_deletion needs_langfuse")
    assert log[0] == ("compose", ("--profile", "langfuse", "up", "-d", "--wait", "langfuse-web", "langfuse-worker"))
    assert log[-1] == ("compose", ("--profile", "*", "stop", "langfuse-web", "langfuse-worker"))


def test_a_scenario_that_needs_next_dev_runs_against_the_dev_server(monkeypatch, tmp_path):
    code, log = _overlay_run(monkeypatch, tmp_path, "needs_next_dev", codes={2: 1})
    assert code == 1
    assert log[-1] == ("pytest", "(not langfuse) and (needs_next_dev)", 1, {"BASE_URL": "http://localhost:4100"})


def _dev_server(monkeypatch, tmp_path, answers):
    seen = {}

    class Popen:
        pid = 4321

        def __init__(self, cmd, **kw):
            seen.update(cmd=cmd, **kw)

        def wait(self, timeout=None):
            seen["waited"] = True

    monkeypatch.setattr(state, "STATE_ROOT", tmp_path)
    monkeypatch.setattr(builds, "gen_stubs", lambda src, name: seen.update(stubs=name))
    monkeypatch.setattr(e2e.subprocess, "Popen", Popen)
    monkeypatch.setattr(e2e.os, "killpg", lambda pid, sig: seen.update(killed=pid))
    monkeypatch.setattr(core, "wait_http", lambda url, timeout=120: seen.update(waited_for=url) or answers)
    return seen


def test_next_dev_serves_the_buyer_app_on_a_free_port_and_is_stopped(monkeypatch, tmp_path):
    seen = _dev_server(monkeypatch, tmp_path, answers=True)
    with e2e.next_dev({"env": "feat", "ports": {"8080": 9080}}, core.REPO) as url:
        assert "killed" not in seen
    buyer = SAMPLE_MAP.path("buyer")
    assert seen["stubs"] == buyer and seen["cwd"] == core.REPO / buyer
    assert seen["cmd"][-1] == url.rsplit(":", 1)[1] and seen["waited_for"] == f"{url}/dev/ui"
    assert seen["env"]["GATEWAY_URL"] == "http://localhost:9080"
    assert seen["killed"] == 4321 and seen["waited"]


def test_a_dev_server_that_never_answers_stops_the_run(monkeypatch, tmp_path):
    seen = _dev_server(monkeypatch, tmp_path, answers=False)
    with pytest.raises(SystemExit, match="next dev"), e2e.next_dev({"env": "feat"}, core.REPO):
        pass
    assert seen["killed"] == 4321


def test_the_ga4_key_is_generated_once_per_run_and_an_existing_one_is_kept(monkeypatch, tmp_path):
    monkeypatch.setenv("E2E_GA4_USER_ID_HMAC_KEY", "")
    _overlay_run(monkeypatch, tmp_path, "")
    first = e2e.os.environ["E2E_GA4_USER_ID_HMAC_KEY"]
    assert re.fullmatch(r"[0-9a-f]{64}", first)
    _overlay_run(monkeypatch, tmp_path / "again", "")
    assert e2e.os.environ["E2E_GA4_USER_ID_HMAC_KEY"] == first


def test_the_ga4_overlay_gives_the_buyer_the_key_of_the_test():
    overlay = ae.yaml.safe_load((core.REPO / "e2e/compose/ga4-user-id.override.yaml").read_text())
    assert overlay["services"] == {"buyer": {"environment": {"GA4_USER_ID_HMAC_KEY": "${E2E_GA4_USER_ID_HMAC_KEY:-}"}}}


def test_images_in_use_survive_a_container_that_another_session_removes(monkeypatch):
    def fake_run(cmd, cwd=None, check=True, capture=False, env=None):
        if cmd[:2] == ["docker", "ps"]:
            return types.SimpleNamespace(returncode=0, stdout="gone\nkept\n", stderr="")
        assert not check
        return types.SimpleNamespace(returncode=1, stdout="sha256:kept\n", stderr="error: no such object: gone")

    monkeypatch.setattr(core, "run", fake_run)
    assert builds.ids_in_use() == {"sha256:kept"}


def test_up_removes_old_images_only_after_the_seed(monkeypatch, tmp_path):
    services = {**SERVICES, "recsys": {"image": "agora-recsys:local", "build": {"context": "/r/contexts/ai/recsys"}}, "analytics": {"image": "agora-analytics:local"}}
    _up_env(monkeypatch, tmp_path, None, services)
    order = []
    monkeypatch.setattr(seed, "seed_recsys", lambda st: order.append("seed") or "run1")
    monkeypatch.setattr(builds, "drop_unused", lambda ids: order.append("drop"))
    ae.cmd_up(_up_args(services=["recsys"], with_=["analytics"]))
    assert order == ["seed", "drop"]


def test_an_env_is_ready_only_after_up_has_finished(monkeypatch, tmp_path):
    _up_env(monkeypatch, tmp_path, None)
    during = []
    state = tmp_path / "feat" / "state.json"
    monkeypatch.setattr(compose, "compose_up", lambda st, services: during.append(json.loads(state.read_text())["ready"]))
    ae.cmd_up(_up_args())
    assert during == [False]
    assert json.loads(state.read_text())["ready"] is True


def _e2e_args(**kw):
    return types.SimpleNamespace(**{"env": "feat", "wt": None, "all": False, "with_overlays": False, "pytest": ["tests/e2e"], **kw})


def _saved(monkeypatch, tmp_path, **kw):
    monkeypatch.setattr(state, "STATE_ROOT", tmp_path)
    st = {"env": "feat", "project": "feat", "src": str(tmp_path), "slot": 0, "ports": {}, "services": ["identity"], "owners": [], "overlays": [], **kw}
    state.save_state(st)
    return st


def test_e2e_refuses_an_env_whose_up_did_not_finish(monkeypatch, tmp_path):
    _saved(monkeypatch, tmp_path, ready=False)
    monkeypatch.setattr(e2e, "run_pytest", lambda *a, **kw: pytest.fail("the tests ran"))
    with pytest.raises(SystemExit, match="did not finish"):
        ae.cmd_e2e(_e2e_args())


def test_e2e_waits_until_the_stack_answers_before_the_tests(monkeypatch, tmp_path):
    _saved(monkeypatch, tmp_path, ready=True)
    order = []
    monkeypatch.setattr(e2e, "wait_ready", lambda st: order.append("wait"))
    monkeypatch.setattr(e2e, "run_pytest", lambda *a, **kw: order.append("tests") or 0)
    with pytest.raises(SystemExit) as e:
        ae.cmd_e2e(_e2e_args())
    assert e.value.code == 0 and order == ["wait", "tests"]


def test_a_stack_is_ready_after_three_quick_answers_in_a_row(monkeypatch):
    answers = iter([None, 0.2, 4.0, 0.3, 0.2, 0.1])
    asked = []
    monkeypatch.setattr(e2e, "login_seconds", lambda url: asked.append(url) or next(answers))
    monkeypatch.setattr(core.time, "sleep", lambda s: None)
    e2e.wait_ready({"env": "feat", "ports": {"8080": 20009}, "services": ["identity"]})
    assert asked == ["http://localhost:20009"] * 6


def test_a_stack_that_stays_slow_stops_the_run(monkeypatch):
    monkeypatch.setattr(e2e, "login_seconds", lambda url: 4.0)
    with pytest.raises(SystemExit, match="slow"):
        e2e.wait_ready({"env": "feat", "ports": {}, "services": ["identity"]}, timeout=0)


def test_an_env_in_use_cannot_be_changed_or_removed(monkeypatch, tmp_path):
    _saved(monkeypatch, tmp_path)
    monkeypatch.setattr(core, "run", lambda *a, **kw: pytest.fail("the env was touched"))
    with state.env_lock("feat", "e2e", shared=True):
        with state.env_lock("feat", "e2e", shared=True):
            pass
        with pytest.raises(SystemExit, match="in use"):
            ae.cmd_down(types.SimpleNamespace(env="feat", force=True))
        with pytest.raises(SystemExit, match="in use"):
            ae.cmd_up(_up_args())
    with state.env_lock("feat", "up"):
        pass


def test_down_refuses_a_name_that_is_not_an_env(monkeypatch, tmp_path):
    monkeypatch.setattr(state, "STATE_ROOT", tmp_path)
    monkeypatch.setattr(core, "run", lambda *a, **kw: pytest.fail("a foreign project was touched"))
    with pytest.raises(SystemExit, match="localinfra"):
        ae.cmd_down(types.SimpleNamespace(env="localinfra", force=False))


def test_down_works_after_the_worktree_is_gone(monkeypatch, tmp_path):
    _saved(monkeypatch, tmp_path, src=str(tmp_path / "gone"))
    calls = []
    monkeypatch.setattr(builds, "env_images", lambda env: [])
    monkeypatch.setattr(core, "out", lambda cmd, cwd=None: "")
    monkeypatch.setattr(core, "run", lambda cmd, **kw: calls.append((cmd, kw.get("cwd"))))
    ae.cmd_down(types.SimpleNamespace(env="feat", force=False))
    assert calls == [(["docker", "compose", "-p", "feat", "down", "-v", "--remove-orphans"], None)]
    assert not (tmp_path / "feat").exists()


def test_up_does_not_take_over_the_env_of_another_worktree(monkeypatch, tmp_path):
    other = tmp_path / "other-worktree"
    other.mkdir()
    prev = {"env": "feat", "slot": 0, "src": str(other), "owners": [], "services": []}
    _up_env(monkeypatch, tmp_path, prev)
    with pytest.raises(SystemExit, match="other-worktree"):
        ae.cmd_up(_up_args())
    ae.cmd_up(_up_args(force=True))
    assert json.loads((tmp_path / "feat" / "state.json").read_text())["src"] != str(other)


def test_a_new_env_skips_slots_that_are_taken_or_have_a_busy_port(monkeypatch, tmp_path):
    _up_env(monkeypatch, tmp_path, None)
    (tmp_path / "a").mkdir()
    (tmp_path / "a" / "state.json").write_text(json.dumps({"env": "a", "slot": 0}))
    monkeypatch.setattr(ports, "listening_ports", lambda: {ports.feature_port(8080, 1)})
    ae.cmd_up(_up_args())
    assert json.loads((tmp_path / "feat" / "state.json").read_text())["slot"] == 2


def test_no_free_slot_is_a_message_not_a_traceback(monkeypatch, tmp_path):
    _up_env(monkeypatch, tmp_path, None)
    for i in range(ports.SLOTS):
        (tmp_path / f"e{i}").mkdir()
        (tmp_path / f"e{i}" / "state.json").write_text(json.dumps({"env": f"e{i}", "slot": i}))
    with pytest.raises(SystemExit, match="no free slot"):
        ae.cmd_up(_up_args())


JOBS = {
    **SERVICES,
    "finetune": {"image": "agora-finetune:local", "profiles": ["jobs"], "build": {"context": "/r/contexts/ai/finetune"}},
    "recsys": {"image": "agora-recsys:local", "profiles": ["jobs"], "build": {"context": "/r/contexts/ai/recsys"}},
    "recsys-nearline": {"image": "agora-recsys:local"},
}


def _job_plan(monkeypatch, files, **kw):
    monkeypatch.setattr(compose, "config", lambda src, overlays: JOBS)
    monkeypatch.setattr(builds, "branch_changed_files", lambda src: files)
    monkeypatch.setattr(builds, "changed_builders", lambda services, src, f: {"finetune", "recsys", "referral"})
    return ae.cmd_plan(_plan_args(**kw))


def test_a_shared_input_does_not_build_a_job_nobody_asked_for(monkeypatch):
    _, _, owners, run_set = _job_plan(monkeypatch, ["packages/python/modelregistry/x.py"])
    assert owners == ["referral"] and not {"finetune", "recsys"} & set(run_set)
    _, _, owners, _ = _job_plan(monkeypatch, ["packages/python/modelregistry/x.py"], with_=["recsys-nearline"])
    assert owners == ["recsys", "referral"]
    _, _, owners, _ = _job_plan(monkeypatch, ["contexts/ai/finetune/main.py"])
    assert owners == ["finetune", "referral"]


def test_a_change_of_the_compose_files_does_not_start_langfuse(monkeypatch):
    services = {**SERVICES, "langfuse-setup": {"image": "agora-langfuse-setup:local", "profiles": ["langfuse"], "build": {"context": "/r/contexts/ai/langfuse"}}}
    monkeypatch.setattr(compose, "config", lambda src, overlays: services)
    monkeypatch.setattr(builds, "branch_changed_files", lambda src: ["infra/compose/infra.yaml"])
    monkeypatch.setattr(builds, "changed_builders", lambda services, src, f: {"langfuse-setup", "referral"})
    _, _, owners, run_set = ae.cmd_plan(_plan_args())
    assert owners == ["referral"] and "langfuse-setup" not in run_set


def test_up_builds_job_images_but_does_not_start_the_jobs(monkeypatch, tmp_path):
    _up_env(monkeypatch, tmp_path, None, JOBS)
    started = []
    monkeypatch.setattr(compose, "compose_up", lambda st, services: started.extend(services))
    ae.cmd_up(_up_args(services=["recsys"]))
    assert "recsys-nearline" in started and "recsys" not in started
    assert "recsys" in json.loads((tmp_path / "feat" / "state.json").read_text())["services"]


def test_an_address_does_not_start_a_service_behind_a_profile():
    services = {
        "eval": {"image": "agora-eval:local", "environment": {"LANGFUSE_BASE_URL": "http://langfuse-web:3000"}},
        "langfuse-web": {"image": "langfuse/langfuse:4", "profiles": ["langfuse"]},
    }
    assert compose.closure(services, {"eval"}) == {"eval"}
    assert compose.closure(services, {"eval"}, with_optional=True) == {"eval", "langfuse-web"}


def test_every_web_app_of_an_env_is_built_with_the_addresses_of_that_env(monkeypatch):
    services = {**SERVICES, "buyer": {"image": "agora-buyer:local", "build": {"context": "/r", "dockerfile": "apps/buyer/Dockerfile"}}}
    monkeypatch.setattr(compose, "config", lambda src, overlays: services)
    monkeypatch.setattr(builds, "branch_changed_files", lambda src: ["contexts/growth/referral/main.go"])
    _, _, owners, _ = ae.cmd_plan(_plan_args(with_=["buyer"]))
    assert owners == ["buyer", "referral"]


def test_overlay_runs_of_two_envs_share_no_host_port_or_folder(monkeypatch, tmp_path):
    monkeypatch.setattr(state, "STATE_ROOT", tmp_path)
    monkeypatch.setattr(compose, "config", lambda src, overlays: SERVICES)
    keys = ("GA4_MOCK_PORT", "EVAL_ANALYTICS_EXPORT_HOST_DIR", "AGORA_ENV")
    envs = [{"env": n, "project": n, "src": str(tmp_path), "slot": i, "ports": {}, "owners": []} for i, n in enumerate(("a", "b"))]
    a, b = (e2e.e2e_exports(st) for st in envs)
    assert all(a[k] != b[k] for k in keys)
    seen = {}
    monkeypatch.setattr(core, "run", lambda cmd, **kw: seen.update(kw["env"]))
    compose.compose(envs[1], "ps")
    assert [seen[k] for k in keys[:2]] == [b[k] for k in keys[:2]]
    assert all(f"{k}='{b[k]}'" in (tmp_path / "b" / "dc.sh").read_text() for k in keys[:2])
    main = e2e.e2e_exports({"env": core.MAIN, "project": core.MAIN_PROJECT, "src": str(tmp_path), "slot": None, "ports": {}, "owners": []})
    assert main["AGORA_ENV"] == core.MAIN and "GA4_MOCK_PORT" not in main


def test_the_standing_overlay_exports_the_warehouse_often():
    overlay = yaml.safe_load((core.REPO / "e2e/compose/standing.yaml").read_text())
    assert int(overlay["services"]["analytics"]["environment"]["PARQUET_EXPORT_INTERVAL_SECONDS"]) <= 15


def test_an_up_in_progress_is_reported_as_in_use(monkeypatch, tmp_path):
    _saved(monkeypatch, tmp_path, ready=False)
    with state.env_lock("feat", "up"), pytest.raises(SystemExit, match="in use .up, pid"):
        ae.cmd_e2e(_e2e_args())


def test_the_in_use_message_names_only_holders_that_still_run(monkeypatch, tmp_path):
    monkeypatch.setattr(state, "STATE_ROOT", tmp_path)
    (tmp_path / "env-feat.lock").write_text("e2e, pid 99999999, since 01:00:00\n")
    with state.env_lock("feat", "e2e", shared=True):
        with pytest.raises(SystemExit) as e, state.env_lock("feat", "down"):
            pass
    assert "99999999" not in str(e.value) and f"pid {e2e.os.getpid()}" in str(e.value)


def test_e2e_refuses_an_env_with_the_ports_of_an_older_tool(monkeypatch, tmp_path):
    _saved(monkeypatch, tmp_path, slot=1, ports={"8080": 39080})
    with pytest.raises(SystemExit, match="port table"):
        ae.cmd_e2e(_e2e_args())


def test_promote_waits_for_nobody_and_refuses_while_main_is_tested(monkeypatch, tmp_path):
    args, calls, _ = _promote_env(monkeypatch, tmp_path, running=set())
    monkeypatch.setattr(builds, "export_main", lambda sha: pytest.fail("the source of the running tests was replaced"))
    with state.env_lock(core.MAIN, "e2e", shared=True), pytest.raises(SystemExit, match="in use"):
        ae.cmd_promote(args)
    assert calls == []


def test_wait_seed_keeps_the_env_from_being_removed(monkeypatch, tmp_path):
    _saved(monkeypatch, tmp_path)
    monkeypatch.setattr(ae, "wait_seed", lambda a: ae.cmd_down(types.SimpleNamespace(env="feat", force=False)))
    with pytest.raises(SystemExit, match="in use"):
        ae.cmd_wait_seed(types.SimpleNamespace(env="feat", timeout=0))
