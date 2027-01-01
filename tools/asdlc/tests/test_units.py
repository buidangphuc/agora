"""units.yaml, its two readers (units.py, unit_path.sh), the counts and the risk routing on the real tree."""
import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "asdlc"))
import asdlc_config  # noqa: E402
import units  # noqa: E402

REAL = units.load(ROOT)
SAMPLE = Path(__file__).parent / "fixtures/units.yaml"


def small_tree(root: Path) -> units.UnitMap:
    (root / "units.yaml").write_text(
        "contexts: {ordering: Ordering}\n"
        "outside: [contracts]\n"
        "units:\n"
        "  order: {path: contexts/ordering/order, kind: go, subdomain: core, cluster: chart}\n"
        "  contracts: {path: contracts, kind: contract, cluster: none}\n"
        "shared: {}\n"
        "inputs: {}\n"
        "other: [docs, tools]\n"
    )
    for path in ("contexts/ordering/order", "contracts", "docs"):
        (root / path).mkdir(parents=True)
    (root / "contexts/ordering/order/FEATURES.yaml").write_text(
        "features: [{status: automated}, {status: planned}, {status: not-testable}]\n"
    )
    return units.load(root)


def commit(root: Path, message: str) -> str:
    git = ["git", "-C", str(root), "-c", "user.name=t", "-c", "user.email=t@local"]
    if not (root / ".git").exists():
        subprocess.run([*git, "init", "-q", "-b", "main"], check=True)
    subprocess.run([*git, "add", "-A"], check=True)
    subprocess.run([*git, "commit", "-q", "--allow-empty", "-m", message], check=True)
    return subprocess.run([*git, "rev-parse", "HEAD"], check=True, capture_output=True, text=True).stdout.strip()


@pytest.fixture
def counted(tmp_path, monkeypatch):
    small_tree(tmp_path)
    path = tmp_path / "units.yaml"
    path.write_text(path.read_text().replace("other: [docs, tools]", "other: [docs, tools, infra]"))
    monkeypatch.setattr(asdlc_config, "routed_files", lambda root, files=None: {"auth": []})
    (tmp_path / "contexts/ordering/order/buf.gen.yaml").write_text("a: 1\n")
    (tmp_path / units.COMPOSE).parent.mkdir(parents=True)
    (tmp_path / units.COMPOSE).write_text("services: {order: {}}\n")
    (tmp_path / "contracts/a.proto").write_text("")
    (tmp_path / "docs/a.md").write_text("")
    return tmp_path, commit(tmp_path, "base")


def test_real_map_matches_the_tree():
    assert units.check(ROOT) == []


def test_real_routing_matches_the_tree():
    assert asdlc_config.tree_errors() == []


@pytest.mark.parametrize("uid", sorted({*REAL.units, *REAL.shared, *(u.final_id for u in REAL.units.values())}))
def test_the_shell_reader_agrees_with_the_loader(uid):
    out = subprocess.run(["bash", str(ROOT / "tools/asdlc/unit_path.sh"), uid], capture_output=True, text=True)
    assert out.stdout.strip() == REAL.path(uid), out.stderr


def test_the_shell_reader_fails_on_an_unknown_id():
    out = subprocess.run(["bash", str(ROOT / "tools/asdlc/unit_path.sh"), "ghost"], capture_output=True, text=True)
    assert out.returncode == 1 and "ghost" in out.stderr


def test_a_unit_is_found_by_its_key_and_by_its_final_id():
    sample = units.UnitMap(yaml.safe_load(SAMPLE.read_text(encoding="utf-8")), ROOT)
    assert sample.unit("e2e") is sample.unit("e2e")
    assert sample.unit("referral").id == "referral"
    assert sample.unit("team-sharing").final_id == "referral"
    assert sample.context(sample.unit("order")) == "ordering"
    assert sample.context(sample.unit("gateway")) is None
    with pytest.raises(units.UnitMapError, match="ghost"):
        sample.unit("ghost")


def test_a_renamed_unit_gets_the_agora_image(tmp_path):
    assert small_tree(tmp_path).unit("order").images == ["agora-order"]


def test_a_small_tree_is_clean(tmp_path):
    m = small_tree(tmp_path)
    assert units.check(tmp_path) == []


def lose(root, key):
    if key == "codegen_files":
        (root / "contexts/ordering/order/buf.gen.yaml").unlink()
    elif key == "manifests":
        (root / "contexts/ordering/order/FEATURES.yaml").unlink()
    elif key == "compose_services":
        (root / units.COMPOSE).write_text("services: {}\n")
    else:
        (root / "contexts/ordering/order/FEATURES.yaml").write_text("features: [{status: planned}, {status: not-testable}]\n")


@pytest.mark.parametrize("key", ["manifests", "compose_services", "codegen_files", "features.automated"])
def test_a_count_under_the_base_fails(counted, key):
    root, base = counted
    lose(root, key)
    commit(root, "less")
    errs = units.check(root, base)
    assert [e for e in errs if e.startswith(f"{key}: ") and "Counts-Fall" in e], errs


def test_a_fall_with_a_reason_passes(counted):
    root, base = counted
    lose(root, "manifests")
    commit(root, "less\n\nCounts-Fall: the unit has no scenario any more")
    assert units.check(root, base) == []


def test_more_than_the_base_passes_without_a_number_to_raise(counted):
    root, base = counted
    (root / units.COMPOSE).write_text("services: {order: {}, shop: {}}\n")
    commit(root, "more")
    assert units.check(root, base) == []


def test_routed_files_are_counted():
    assert units.fallen({units.ROUTED: {"payment": 6}}, {units.ROUTED: {"payment": 7}})[0].startswith("routed_files.payment: 6, the base has 7")


def test_a_directory_outside_the_map_fails(tmp_path):
    small_tree(tmp_path)
    (tmp_path / "contexts/ordering/ghost").mkdir()
    (tmp_path / "ghost").mkdir()
    errs = units.check(tmp_path)
    assert [e.split("/ is")[0] for e in errs] == ["contexts/ordering/ghost", "ghost"]


def test_the_migrations_of_a_unit_with_a_database_belong_to_it(tmp_path):
    small_tree(tmp_path)
    path = tmp_path / "units.yaml"
    path.write_text(path.read_text().replace("kind: go,", "kind: go, db: order_db, risk: [payment],"))
    folder = "contexts/ordering/migrations/order"
    assert units.load(tmp_path).risk_paths()["payment"] == ["contexts/ordering/order"]
    (tmp_path / folder).mkdir(parents=True)
    m = units.load(tmp_path)
    assert units.check(tmp_path) == []
    assert [u.id for u in m.affected([f"{folder}/0001_init.up.sql"])] == ["order"]
    assert m.risk_paths()["payment"] == ["contexts/ordering/order", folder]
    (tmp_path / "contexts/ordering/migrations/ghost").mkdir()
    assert [e.split("/ is")[0] for e in units.check(tmp_path)] == ["contexts/ordering/migrations/ghost"]


def test_a_unit_without_a_database_has_no_migrations(tmp_path):
    assert small_tree(tmp_path).unit("order").migrations is None


@pytest.mark.parametrize("path", [
    "{go-image}/migrations.Dockerfile", "{go-image}/migrations.Dockerfile.dockerignore", "{compose}/postgres-init/10-create-service-databases.sh",
])
def test_the_recipe_and_the_roles_of_migrations_select_every_go_unit(path):
    real = REAL.expand(path)
    assert (ROOT / real).is_file()
    assert {u.id for u in REAL.affected([real], "go")} == {u.id for u in REAL.of_kind("go")}


@pytest.mark.parametrize("name", ["go.Dockerfile", "migrations.Dockerfile"])
def test_an_image_recipe_is_routed_to_every_risk_it_builds(name):
    assert {"auth", "pii", "payment"} <= asdlc_config.route([REAL.expand(f"{{go-image}}/{name}")])


def test_manifests_refuse_a_moved_unit_the_map_does_not_know(tmp_path):
    small_tree(tmp_path)
    (tmp_path / "contexts/ordering/order").rename(tmp_path / "contexts/ordering/moved")
    with pytest.raises(units.UnitMapError) as e:
        units.load(tmp_path).manifests()
    assert "no contexts/ordering/order/ directory" in str(e.value)
    assert "contexts/ordering/moved/ has a FEATURES.yaml" in str(e.value)


def test_a_manifest_in_a_dot_directory_is_ignored(tmp_path):
    small_tree(tmp_path)
    copy = tmp_path / ".claude/worktrees/x/order"
    copy.mkdir(parents=True)
    (copy / "FEATURES.yaml").write_text("features: []\n")
    assert units.load(tmp_path).path_errors() == []


def test_a_duplicate_key_fails(tmp_path):
    small_tree(tmp_path)
    path = tmp_path / "units.yaml"
    path.write_text(path.read_text().replace("units:\n", "units:\n  order: {}\n"))
    with pytest.raises(units.UnitMapError, match="order twice"):
        units.load(tmp_path)


def test_a_required_input_that_matches_nothing_fails(tmp_path):
    small_tree(tmp_path)
    path = tmp_path / "units.yaml"
    path.write_text(path.read_text().replace("inputs: {}", 'inputs: {go: [package.json, "?go.mod"]}'))
    assert units.load(tmp_path).input_errors() == ["units.yaml: input package.json of go matches nothing in the tree."]


def test_every_shared_web_package_is_an_input_of_the_web_images():
    web = REAL.path("web")
    packages = {p.parent.name for p in (ROOT / web).glob("*/package.json")} - {"template"}
    assert "ui" in packages
    apps = {u.id for u in REAL.of_kind("web")}
    for package in packages:
        assert {u.id for u in REAL.affected([f"{web}/{package}/src/index.ts"], "web")} == apps, package


def test_the_shared_consent_cookie_table_is_an_input_of_the_gateway():
    table = REAL.expand("{web}/analytics/testdata/consent-cookies.json")
    assert "gateway" in {u.id for u in REAL.affected([table], "go")}


def test_the_cockpit_answer_of_the_gateway_is_an_input_of_the_admin_app():
    golden = REAL.expand("{gateway}/internal/edge/testdata/cockpit.golden.json")
    assert {u.id for u in REAL.affected([golden], "web")} == {"admin"}


def test_a_golden_event_is_an_input_of_the_units_that_read_it():
    for golden, readers in {
        "{order}/internal/events/testdata/order_paid.golden.json": {"order", "payment", "logistics"},
        "{payment}/internal/payment/testdata/payment_settled.golden.json": {"order", "payment"},
        "{identity}/internal/identity/testdata/user_erased.golden.json": {"identity", "payment"},
    }.items():
        assert {u.id for u in REAL.affected([REAL.expand(golden)], "go")} == readers


def test_the_golden_chat_event_is_an_input_of_its_readers():
    golden = REAL.expand("{chat}/internal/events/testdata/chat_message_event.golden.json")
    assert {"chat", "gateway", "notification"} <= {u.id for u in REAL.affected([golden], "go")}


def test_a_glob_that_matches_no_tracked_file_fails():
    cfg = asdlc_config.load()
    cfg["routing"] = {**cfg["routing"], "pii": [*cfg["routing"]["pii"], "team-ghost/**"]}
    assert asdlc_config.tree_errors(config=cfg) == ["routing.pii: team-ghost/** matches no tracked file"]


@pytest.mark.parametrize("path", [
    "{admin}/src/middleware.ts",
    "{admin}/src/lib/gateway/session.ts",
    "{buyer}/src/middleware.ts",
    "{seller}/src/lib/session-config.ts",
    "{web}/session/src/token.ts",
    "{web}/gateway-server/src/refresh.ts",
    "{gateway}/internal/edge/interceptors.go",
    "{gateway}/internal/edge/forward.go",
    "{gateway}/internal/edge/session_principal.go",
    "{gateway}/internal/edge/accountadmin.go",
    "{gateway}/internal/edge/verification.go",
    "{gateway}/internal/edge/eval.go",
    "{gateway}/internal/revocation/denylist.go",
    "{gateway}/internal/revocation/consumer.go",
    "{admin}/src/app/admin/layout.tsx",
    "{admin}/src/domain/areas.ts",
    "{admin}/src/features/admin/kycActions.ts",
    "{admin}/src/features/dispute/actions.ts",
    "{shipping}/src/lib/session.ts",
    "{shipping}/src/lib/clients.ts",
    "{shipping}/src/features/parcels/actions.ts",
    "{go-sdk}/pkg/upstream/upstream.go",
    "{ai}/app/core/middleware.py",
    "{gitops}/chart/templates/networkpolicy.yaml",
])
def test_auth_code_the_globs_used_to_miss_is_routed(path):
    real = REAL.expand(path)
    assert (ROOT / real).is_file(), real
    assert "auth" in asdlc_config.route([real])


def test_unit_risk_tags_route_every_file_of_the_unit():
    assert asdlc_config.route([REAL.expand("{payment}/any/file.go")]) == {"payment"}
    assert {"auth", "pii"} <= asdlc_config.route([REAL.expand("{identity}/any/file.go")])
    assert asdlc_config.route([REAL.expand("{proto}/a/v1/a.proto")]) == {"proto"}
