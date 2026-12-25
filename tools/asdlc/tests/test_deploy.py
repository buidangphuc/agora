import json
import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools/devenv"))
import agora_env as ae  # noqa: E402
import deploy  # noqa: E402
import gitea  # noqa: E402


def git(cwd, *args):
    cmd = ["git", "-c", "user.name=t", "-c", "user.email=t@local", *args]
    return subprocess.run(cmd, cwd=cwd, check=True, capture_output=True, text=True).stdout.strip()


@pytest.fixture
def world(tmp_path, monkeypatch):
    git(tmp_path, "init", "-q", "--bare", "-b", "main", "gitops.git")
    root = tmp_path / "agora"
    settings = root / "infra/gitops/envs/dev"
    (settings / "services").mkdir(parents=True)
    (settings / "stores.yaml").write_text("stores: '{pg.yaml}'\n")
    for name in ("audit", "promotion", "referral", "gateway"):
        (settings / f"services/{name}.yaml").write_text("env: {}\n")
    for path in ("contexts/audit/audit", "contexts/growth/promotion", "contexts/growth/referral", "edge/gateway"):
        (root / path).mkdir(parents=True)
        (root / path / "main.go").write_text("1")
    git(root, "init", "-q", "-b", "main")
    save(root)
    units = ae.unit_map(ROOT)
    monkeypatch.setattr(ae, "unit_map", lambda src=None: units)
    monkeypatch.setattr(gitea, "remote", lambda repo: str(tmp_path / f"{repo}.git"))
    monkeypatch.setattr(gitea, "SECRET", tmp_path / "password")
    monkeypatch.setattr(deploy, "refresh", lambda: None)
    monkeypatch.setattr(deploy, "add_secrets", lambda root, env: None)
    return root


@pytest.fixture
def steps(world, monkeypatch):
    seen = {"tested": [], "built": [], "fail": {}, "waited": 0}

    def build(root, services, commit, addresses):
        seen["built"] += services
        made = {s: f"sha-{s}-{(root / PATHS[s] / 'main.go').read_text()}" for s in services}
        return {s: {"tag": tag, "migrateTag": tag} for s, tag in made.items()}

    def wait(env, docs, timeout):
        seen["waited"] += 1
        return seen["fail"].pop(seen["waited"], {})

    monkeypatch.setattr(deploy, "test_units", lambda root, services: seen["tested"].append(sorted(services)))
    monkeypatch.setattr(deploy, "build", build)
    monkeypatch.setattr(deploy, "wait", wait)
    return seen


PATHS = {"audit": "contexts/audit/audit", "promotion": "contexts/growth/promotion", "referral": "contexts/growth/referral", "gateway": "edge/gateway"}


def save(root):
    git(root, "add", "-A")
    git(root, "commit", "-q", "-m", "x")
    return git(root, "rev-parse", "HEAD")


def edit(root, service, text, name="main.go"):
    (root / PATHS[service] / name).write_text(text)
    return save(root)


def save_docs(root):
    (root / "README.md").write_text("docs")
    return save(root)


def bare(root):
    return root.parent / "gitops.git"


def release(root, name):
    return yaml.safe_load(git(bare(root), "show", f"main:envs/dev/releases/{name}.yaml"))


def tags(root, name, key="tag"):
    return {s["name"]: s[key] for s in release(root, name)["services"]}


def commits(root):
    return int(git(bare(root), "rev-list", "--count", "main"))


def test_a_release_names_the_services_and_the_settings_of_one_context(world, steps):
    deploy.deploy("dev", ["growth"], root=world)
    doc = release(world, "growth")
    assert doc["context"] == "growth" and doc["status"] == "healthy"
    assert doc["commit"] == git(world, "rev-parse", "HEAD")
    assert doc["services"] == [
        {"name": "promotion", "tag": "sha-promotion-1", "migrateTag": "sha-promotion-1"},
        {"name": "referral", "tag": "sha-referral-1", "migrateTag": "sha-referral-1"},
    ]
    assert git(bare(world), "ls-tree", "--name-only", "main:envs/dev/releases") == "growth.yaml"
    assert git(bare(world), "log", "-1", "--format=%s", doc["configRevision"]).startswith("gitops: publish")


def test_changed_settings_reach_only_the_context_that_is_released(world, steps):
    deploy.deploy("dev", ["audit", "growth"], root=world)
    audit, growth = release(world, "audit"), release(world, "growth")
    (world / "infra/gitops/envs/dev/services/audit.yaml").write_text("env: { A: b }\n")
    save(world)
    gitea.publish(world)
    assert (release(world, "audit"), release(world, "growth")) == (audit, growth)
    deploy.deploy("dev", ["audit"], root=world)
    assert release(world, "audit")["configRevision"] != audit["configRevision"]
    assert release(world, "growth") == growth


def test_a_release_file_does_not_count_as_a_setting(world, steps):
    deploy.deploy("dev", ["audit"], root=world)
    first = release(world, "audit")["configRevision"]
    deploy.deploy("dev", ["edge"], root=world)
    assert release(world, "edge")["configRevision"] == first


def test_contexts_released_together_are_one_commit(world, steps):
    gitea.publish(world)
    before = commits(world)
    deploy.deploy("dev", ["platform", "audit", "growth"], root=world)
    assert commits(world) == before + 2
    assert git(bare(world), "log", "-2", "--format=%s").split("\n") == [
        "dev: platform audit growth healthy", "dev: release platform audit growth"]
    assert len(git(bare(world), "show", "--name-only", "--format=", "main~1").split()) == 3
    assert release(world, "platform")["stores"] == "{pg.yaml}"


@pytest.mark.parametrize("env,name,message", [
    ("dev", "shop", "unknown context shop"),
    ("dev", "messaging", "messaging has no settings in envs/dev/services"),
    ("dev", "ai", "ai has no settings in envs/dev/services"),
    ("prod", "audit", "unknown environment prod"),
])
def test_an_unknown_target_changes_nothing(world, steps, env, name, message):
    gitea.publish(world)
    before = commits(world)
    with pytest.raises(SystemExit, match=message):
        deploy.deploy(env, ["audit", name], root=world)
    assert commits(world) == before and steps["tested"] == []


def test_only_changed_services_are_tested_and_built(world, steps):
    deploy.deploy("dev", ["growth"], root=world)
    assert (steps["tested"], steps["built"]) == ([["promotion", "referral"]], ["promotion", "referral"])
    edit(world, "audit", "2")
    edit(world, "referral", "docs", name="README.md")
    edit(world, "promotion", "2")
    deploy.deploy("dev", ["growth"], root=world)
    assert (steps["tested"][1:], steps["built"][2:]) == ([["promotion"]], ["promotion"])
    assert tags(world, "growth") == {"promotion": "sha-promotion-2", "referral": "sha-referral-1"}


def test_uncommitted_code_is_refused(world, steps):
    (world / PATHS["audit"] / "main.go").write_text("dirty")
    with pytest.raises(SystemExit, match="uncommitted changes"):
        deploy.deploy("dev", ["audit"], root=world)
    assert steps["built"] == []


def test_a_failing_test_stops_the_release(world, steps, monkeypatch):
    deploy.deploy("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    before = commits(world)

    def red(root, services):
        raise SystemExit("deploy: tests failed: audit")

    monkeypatch.setattr(deploy, "test_units", red)
    with pytest.raises(SystemExit, match="tests failed: audit"):
        deploy.deploy("dev", ["audit"], root=world)
    assert commits(world) == before and steps["built"] == ["audit"]


@pytest.fixture
def images(world, monkeypatch):
    seen = {"built": []}
    inputs = {"agora-promotion": PATHS["promotion"], "agora-referral": PATHS["referral"], "agora-gateway": PATHS["gateway"],
              "agora-audit": PATHS["audit"], "agora-growth-migrations": "contexts/growth/migrations", "agora-audit-migrations": "contexts/audit/migrations"}

    def push_image(ref, repo):
        seen["built"].append(repo)
        code = "".join(f.read_text() for f in sorted((world / inputs[repo]).rglob("*")) if f.is_file())
        recipe = (world / RECIPE).read_text() if repo.endswith("-migrations") else ""
        return f"{repo}-{code}{recipe}"

    for name in ("audit/migrations/audit", "growth/migrations/promotion", "growth/migrations/referral"):
        (world / "contexts" / name).mkdir(parents=True)
        (world / "contexts" / name / "0001_init.up.sql").write_text("a")
    (world / RECIPE).parent.mkdir(parents=True)
    (world / RECIPE).write_text("r")
    save(world)
    monkeypatch.setattr(ae, "push_image", push_image)
    monkeypatch.setattr(ae, "gen_stubs", lambda root, path: None)
    monkeypatch.setattr(ae, "run", lambda cmd, **kw: None)
    monkeypatch.setattr(deploy, "test_units", lambda root, services: None)
    monkeypatch.setattr(deploy, "wait", lambda env, docs, timeout: {})
    return seen


RECIPE = "infra/docker/migrations.Dockerfile"


def test_an_sql_change_releases_a_new_migration_image(world, images):
    deploy.deploy("dev", ["growth"], root=world)
    assert images["built"] == ["agora-promotion", "agora-referral", "agora-growth-migrations"]
    before, migrated = tags(world, "growth"), tags(world, "growth", "migrateTag")
    assert migrated == {"promotion": "agora-growth-migrations-aar", "referral": "agora-growth-migrations-aar"}
    images["built"].clear()
    (world / "contexts/growth/migrations/promotion/0002_more.up.sql").write_text("b")
    save(world)
    deploy.deploy("dev", ["growth"], root=world)
    assert images["built"] == ["agora-promotion", "agora-growth-migrations"]
    assert tags(world, "growth") == before
    assert tags(world, "growth", "migrateTag") == {
        "promotion": "agora-growth-migrations-abar", "referral": migrated["referral"]}


def test_a_rollback_past_new_sql_is_refused(world, images):
    deploy.deploy("dev", ["audit", "growth"], root=world)
    edit(world, "promotion", "2")
    deploy.deploy("dev", ["audit", "growth"], root=world)
    (world / "contexts/growth/migrations/promotion/0002_more.up.sql").write_text("b")
    save(world)
    deploy.deploy("dev", ["growth"], root=world)
    save_docs(world)
    deploy.deploy("dev", ["growth"], root=world)
    before = commits(world)
    with pytest.raises(SystemExit, match="only the SQL of growth differs"):
        deploy.rollback("dev", ["growth"], root=world)
    assert commits(world) == before


def test_a_changed_recipe_builds_every_migration_image_again(world, images):
    deploy.deploy("dev", ["audit", "growth"], root=world)
    (world / RECIPE).write_text("s")
    save(world)
    deploy.deploy("dev", ["audit", "growth"], root=world)
    assert tags(world, "audit", "migrateTag") == {"audit": "agora-audit-migrations-as"}
    assert tags(world, "growth", "migrateTag") == dict.fromkeys(("promotion", "referral"), "agora-growth-migrations-aas")


def test_a_service_without_a_database_gets_no_migration_image(world, images):
    deploy.deploy("dev", ["edge"], root=world)
    assert images["built"] == ["agora-gateway"]
    assert tags(world, "edge", "migrateTag") == tags(world, "edge")


def test_the_images_of_a_run_wait_for_the_build_lock_once(monkeypatch, tmp_path):
    units, seen = ae.unit_map(ROOT), []
    monkeypatch.setattr(ae, "unit_map", lambda src=None: units)
    monkeypatch.setattr(ae, "gen_stubs", lambda root, path: None)
    monkeypatch.setattr(ae, "push_image", lambda ref, repo: f"sha-{ref}")
    monkeypatch.setattr(ae, "run", lambda cmd, **kw: seen.append([str(c) for c in cmd]))
    tags = deploy.build(tmp_path, ["audit", "promotion"], "0123456789abcdef", {})
    assert tags == {name: {"tag": f"sha-agora-{name}:0123456789ab", "migrateTag": f"sha-agora-{context}-migrations:0123456789ab"}
                    for name, context in (("audit", "audit"), ("promotion", "growth"))}
    locked = [c for c in seen if c[0].endswith("buildlock.sh")]
    assert len(locked) == 1
    assert locked[0][-1].count("docker build") == 4 and "UNIT=contexts/growth/promotion " in locked[0][-1]
    assert "-f infra/docker/migrations.Dockerfile --build-arg UNIT=contexts/growth/migrations " in locked[0][-1]


@pytest.mark.parametrize("services,jobs", [(["audit", "promotion"], ["go"]), (["admin"], ["web"]), (["audit", "admin"], ["go", "web"])])
@pytest.mark.parametrize("code", [1, 0])
def test_the_gate_tests_the_named_services(monkeypatch, tmp_path, services, jobs, code):
    units, seen = ae.unit_map(ROOT), {}
    monkeypatch.setattr(ae, "unit_map", lambda src=None: units)

    def call(cmd, cwd=None, env=None):
        seen.update(cmd=cmd, cwd=cwd, units=env["UNITS"])
        return code

    monkeypatch.setattr(deploy.subprocess, "call", call)
    if code:
        with pytest.raises(SystemExit, match=f"tests failed: {' '.join(services)}"):
            deploy.test_units(tmp_path, services)
    else:
        deploy.test_units(tmp_path, services)
    assert seen == {"cmd": ["tools/asdlc/ci_local.sh", *jobs], "cwd": tmp_path, "units": " ".join(services)}


def test_a_python_service_is_refused(monkeypatch, tmp_path):
    units = ae.unit_map(ROOT)
    monkeypatch.setattr(ae, "unit_map", lambda src=None: units)
    monkeypatch.setattr(deploy.subprocess, "call", lambda *args, **kw: pytest.fail("the gate must not run"))
    with pytest.raises(SystemExit, match="not python"):
        deploy.test_units(tmp_path, ["audit", "ai"])


def test_a_missing_secret_stops_the_release(world, steps, monkeypatch):
    gitea.publish(world)
    before, seen = commits(world), []

    def fail(root, env):
        seen.append((root, env))
        raise SystemExit("deploy: the secrets of dev are not complete")

    monkeypatch.setattr(deploy, "add_secrets", fail)
    with pytest.raises(SystemExit, match="not complete"):
        deploy.deploy("dev", ["audit"], root=world)
    assert (seen, commits(world), steps["tested"], steps["built"]) == ([(world, "dev")], before, [], [])


@pytest.mark.parametrize("code", [1, 0])
def test_the_secrets_script_of_the_checkout_runs_for_the_environment(monkeypatch, tmp_path, code):
    calls = []
    monkeypatch.setattr(deploy.subprocess, "call", lambda cmd, **kw: calls.append(cmd) or code)
    if code:
        with pytest.raises(SystemExit, match="secrets of staging"):
            deploy.add_secrets(tmp_path, "staging")
    else:
        deploy.add_secrets(tmp_path, "staging")
    assert calls == [["bash", str(tmp_path / "infra/cluster/env-secrets.sh"), "staging"]]
    assert (ROOT / "infra/cluster/env-secrets.sh").is_file()


ADMIN = "infra/gitops/envs/dev/services/admin.yaml"


def web_app(root, address="https://api.dev.localtest.me"):
    (root / "apps/admin").mkdir(parents=True, exist_ok=True)
    (root / "apps/admin/main.go").write_text("1")
    (root / "apps/admin/Dockerfile").write_text(
        'ARG NEXT_PUBLIC_APP_ENV=""\nENV NEXT_PUBLIC_APP_ENV=${NEXT_PUBLIC_APP_ENV}\nARG NEXT_PUBLIC_GATEWAY_URL=""\nARG NODE=22\n')
    (root / ADMIN).write_text(yaml.safe_dump({"build": {"NEXT_PUBLIC_APP_ENV": "dev", "NEXT_PUBLIC_GATEWAY_URL": address}}))
    save(root)


def test_a_web_app_is_built_with_the_addresses_of_its_environment(world, monkeypatch):
    web_app(world, "https://api.dev.localtest.me/a b")
    stubs, seen = [], []
    monkeypatch.setattr(ae, "gen_stubs", lambda root, path: stubs.append(path))
    monkeypatch.setattr(ae, "push_image", lambda ref, repo: f"sha-{repo}")
    monkeypatch.setattr(ae, "run", lambda cmd, **kw: seen.append([str(c) for c in cmd]))
    addresses = deploy.addresses_of(world, "dev", ["audit", "promotion", "admin"])
    built = deploy.build(world, ["audit", "promotion", "admin"], "0123456789abcdef", addresses)
    assert built["admin"] == {"tag": "sha-agora-admin", "migrateTag": "sha-agora-admin"}
    (script,) = [c[-1] for c in seen if c[0].endswith("buildlock.sh")]
    (command,) = [c for c in script.split(" && ") if "agora-admin:" in c]
    assert command == ("docker build -q -t agora-admin:0123456789ab -f apps/admin/Dockerfile --build-arg NEXT_PUBLIC_APP_ENV=dev "
                       "--build-arg 'NEXT_PUBLIC_GATEWAY_URL=https://api.dev.localtest.me/a b' .")
    assert "NEXT_PUBLIC" not in script.replace(command, "")
    assert stubs == [PATHS["promotion"], "apps/admin"]


def test_a_web_app_without_an_address_is_refused(world, steps):
    web_app(world, "")
    gitea.publish(world)
    before = commits(world)
    with pytest.raises(SystemExit, match="admin.*NEXT_PUBLIC_GATEWAY_URL.*envs/dev/services/admin.yaml"):
        deploy.deploy("dev", ["audit", "admin"], root=world)
    assert (commits(world), steps["tested"], steps["built"]) == (before, [], [])


def test_every_web_app_of_an_environment_has_its_addresses():
    found = {}
    for stores in (ROOT / "infra/gitops/envs").glob("*/stores.yaml"):
        services = [f.stem for f in (stores.parent / "services").glob("*.yaml")]
        found[stores.parent.name] = deploy.addresses_of(ROOT, stores.parent.name, services)
    assert found["dev"]["admin"]["NEXT_PUBLIC_GATEWAY_URL"] == "https://api.dev.localtest.me"


def test_a_changed_address_builds_only_the_web_app_again(world, steps, monkeypatch):
    monkeypatch.setitem(PATHS, "admin", "apps/admin")
    web_app(world)
    deploy.deploy("dev", ["admin", "audit"], root=world)
    deploy.deploy("dev", ["admin", "audit"], root=world)
    assert steps["built"] == ["admin", "audit"]
    web_app(world, "https://api.other.localtest.me")
    (world / "infra/gitops/envs/dev/services/audit.yaml").write_text("env: { A: b }\n")
    save(world)
    deploy.deploy("dev", ["admin", "audit"], root=world)
    assert steps["built"] == ["admin", "audit", "admin"]


def test_a_failed_release_returns_to_the_last_healthy_one(world, steps):
    deploy.deploy("dev", ["audit", "growth"], root=world)
    good = {n: release(world, n) for n in ("audit", "growth")}
    edit(world, "audit", "2")
    edit(world, "promotion", "2")
    steps["fail"] = {2: {"promotion": "health Degraded"}}
    with pytest.raises(SystemExit, match="dev-promotion: health Degraded.*restored"):
        deploy.deploy("dev", ["audit", "growth"], root=world)
    assert tags(world, "audit") == {"audit": "sha-audit-1"}
    assert tags(world, "growth") == {"promotion": "sha-promotion-1", "referral": "sha-referral-1"}
    assert release(world, "growth")["commit"] == good["growth"]["commit"]
    assert release(world, "growth")["status"] == "healthy"
    assert git(bare(world), "log", "-1", "--format=%s") == "dev: restore audit growth"


def test_after_a_failed_release_the_same_code_is_tested_and_built_again(world, steps):
    deploy.deploy("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    steps["fail"] = {2: {"audit": "health Degraded"}}
    with pytest.raises(SystemExit):
        deploy.deploy("dev", ["audit"], root=world)
    deploy.deploy("dev", ["audit"], root=world)
    assert steps["tested"] == [["audit"]] * 3
    assert tags(world, "audit") == {"audit": "sha-audit-2"}


def test_a_first_release_that_fails_has_nothing_to_restore(world, steps):
    steps["fail"] = {1: {"audit": "no Application yet"}}
    with pytest.raises(SystemExit, match="no healthy release to restore"):
        deploy.deploy("dev", ["audit"], root=world)
    assert release(world, "audit")["status"] == "pending"


def test_a_rollback_keeps_the_newest_migrations(world, steps):
    deploy.deploy("dev", ["growth"], root=world)
    edit(world, "promotion", "2")
    deploy.deploy("dev", ["growth"], root=world)
    deploy.rollback("dev", ["growth"])
    assert tags(world, "growth") == {"promotion": "sha-promotion-1", "referral": "sha-referral-1"}
    assert tags(world, "growth", "migrateTag") == {"promotion": "sha-promotion-2", "referral": "sha-referral-1"}
    assert release(world, "growth")["status"] == "healthy"
    assert len(steps["tested"]) == 2


def test_a_rollback_after_a_restore_goes_to_the_release_before_it(world, steps):
    deploy.deploy("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    deploy.deploy("dev", ["audit"], root=world)
    edit(world, "audit", "3")
    steps["fail"] = {3: {"audit": "health Degraded"}}
    with pytest.raises(SystemExit, match="restored"):
        deploy.deploy("dev", ["audit"], root=world)
    assert (tags(world, "audit"), tags(world, "audit", "migrateTag")) == ({"audit": "sha-audit-2"}, {"audit": "sha-audit-3"})
    deploy.rollback("dev", ["audit"], root=world)
    assert (tags(world, "audit"), tags(world, "audit", "migrateTag")) == ({"audit": "sha-audit-1"}, {"audit": "sha-audit-3"})


@pytest.mark.parametrize("reason,kept", [("health Degraded", "2"), ("OutOfSync: migrate failed", "1")])
def test_a_restore_keeps_new_migrations_only_when_they_ran(world, steps, reason, kept):
    deploy.deploy("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    steps["fail"] = {2: {"audit": reason}}
    with pytest.raises(SystemExit):
        deploy.deploy("dev", ["audit"], root=world)
    assert tags(world, "audit", "migrateTag") == {"audit": f"sha-audit-{kept}"}


def test_a_rollback_without_an_earlier_release_changes_nothing(world, steps):
    deploy.deploy("dev", ["audit"], root=world)
    before = commits(world)
    with pytest.raises(SystemExit, match="audit has no earlier healthy release"):
        deploy.rollback("dev", ["audit"])
    assert commits(world) == before


def test_a_removed_release_file_starts_the_history_again(world, steps):
    deploy.deploy("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    deploy.deploy("dev", ["audit"], root=world)
    gitea.write("remove", lambda tree: (tree / "envs/dev/releases/audit.yaml").unlink())
    edit(world, "audit", "3")
    deploy.deploy("dev", ["audit"], root=world)
    with pytest.raises(SystemExit, match="audit has no earlier healthy release"):
        deploy.rollback("dev", ["audit"])


def parameters(tag, migrate_tag):
    return [{"name": "images.agora-audit", "value": tag}, {"name": "migrate.tag", "value": migrate_tag}]


def application(**over):
    source = {"repoURL": "r", "targetRevision": "rev2", "helm": {"parameters": parameters("sha-2", "sha-m2")}}
    app = {
        "spec": {"sources": [{"repoURL": "r", "targetRevision": "rev2", "ref": "values"}, source]},
        "status": {"operationState": {"phase": "Succeeded"}, "health": {"status": "Healthy"}, "sync": {"status": "Synced"}},
    }
    app["status"]["sync"]["comparedTo"] = {"sources": app["spec"]["sources"]}
    for path, value in over.items():
        node = app
        *parents, last = path.split("__")
        for key in parents:
            node = node[int(key)] if isinstance(node, list) else node[key]
        node[int(last) if isinstance(node, list) else last] = value
    return app


OWN = application()["spec"]["sources"]


@pytest.mark.parametrize("over,reason", [
    ({}, ""),
    ({"spec__sources__0__targetRevision": "rev1"}, "new settings"),
    ({"spec__sources__1__helm": {"parameters": parameters("sha-1", "sha-m2")}}, "new image"),
    ({"spec__sources__1__helm": {"parameters": parameters("sha-2", "sha-m1")}}, "new migration image"),
    ({"spec__sources__1__helm": {"parameters": parameters("sha-m2", "sha-2")}}, "new migration image"),
    ({"status__sync__comparedTo": {"sources": []}}, "Synced"),
    ({"status__sync__status": "OutOfSync"}, "OutOfSync"),
    ({"status__operationState": {"phase": "Failed", "message": "migrate failed", "operation": {"sync": {"sources": OWN}}}}, "migrate failed"),
    ({"status__operationState": {"phase": "Failed", "message": "terminated", "operation": {"sync": {"sources": []}}}}, ""),
    ({"status__health__status": "Degraded"}, "Degraded"),
])
def test_healthy_alone_is_not_enough(over, reason):
    found = deploy.problem(application(**over), "rev2", "sha-2", "sha-m2")
    assert (reason in found) if reason else found == ""


OLD_SYNC = {"phase": "Running", "message": "waiting for hook", "operation": {"sync": {"sources": [{"targetRevision": "rev1"}]}}}
AUDIT = {"audit": {"configRevision": "rev2", "services": [{"name": "audit", "tag": "sha-2", "migrateTag": "sha-m2"}]}}


@pytest.fixture
def cluster(monkeypatch):
    state = {"apps": [], "patches": []}

    def kube(*args, **kw):
        if "patch" in args:
            state["patches"].append((args[args.index("application") + 1], json.loads(args[-1])))
            return subprocess.CompletedProcess(args, 0, "", "")
        app = state["apps"].pop(0) if len(state["apps"]) > 1 else state["apps"][0]
        return subprocess.CompletedProcess(args, 0, json.dumps(app), "")

    monkeypatch.setattr(ae, "kube", kube)
    monkeypatch.setattr(deploy.time, "sleep", lambda s: None)
    return state


def test_a_sync_of_an_older_release_is_stopped(cluster):
    cluster["apps"] = [application(status__operationState=OLD_SYNC, status__sync__status="OutOfSync"), application()]
    assert deploy.wait("dev", AUDIT, 5) == {}
    assert cluster["patches"] == [("dev-audit", {"status": {"operationState": {"phase": "Terminating"}}})]


def test_a_running_sync_of_this_release_is_left_alone(cluster):
    sources = application()["spec"]["sources"]
    own = {"phase": "Running", "operation": {"sync": {"sources": sources}}}
    cluster["apps"] = [application(status__operationState=own, status__sync__status="OutOfSync"), application()]
    assert deploy.wait("dev", AUDIT, 5) == {}
    assert cluster["patches"] == []


def test_a_release_that_does_not_get_healthy_is_stopped_and_is_an_error(cluster):
    sources = application()["spec"]["sources"]
    own = {"phase": "Running", "message": "migrate failed", "operation": {"sync": {"sources": sources}}}
    cluster["apps"] = [application(status__operationState=own, status__sync__status="OutOfSync")]
    assert deploy.wait("dev", AUDIT, 0.05) == {"audit": "OutOfSync: migrate failed"}
    assert cluster["patches"] == [("dev-audit", {"status": {"operationState": {"phase": "Terminating"}}})]


def test_the_command_asks_for_the_applicationsets_of_the_template(monkeypatch):
    asked = set()
    monkeypatch.setattr(ae, "kube", lambda *args, **kw: asked.add(args[args.index("applicationset") + 1]) or subprocess.CompletedProcess(args, 0, "", ""))
    assert deploy.running()
    deploy.refresh()
    sets = yaml.safe_load_all((ROOT / "infra/gitops/environments/appsets.yaml").read_text())
    assert asked == {s["metadata"]["name"] for s in sets}


def test_a_release_waits_for_its_migration_image(cluster):
    old = application(spec__sources__1__helm={"parameters": parameters("sha-2", "sha-m1")})
    old["status"]["sync"]["comparedTo"] = {"sources": old["spec"]["sources"]}
    cluster["apps"] = [old]
    assert deploy.wait("dev", AUDIT, 0.05) == {"audit": "waits for the new migration image"}
    cluster["apps"] = [old, application()]
    assert deploy.wait("dev", AUDIT, 5) == {}
    assert cluster["apps"] == [application()]
