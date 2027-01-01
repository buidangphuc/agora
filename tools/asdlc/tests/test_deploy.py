import json
import shutil
import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools/devenv"))
import agora_env as ae  # noqa: E402
import ci  # noqa: E402
import deploy  # noqa: E402
import gitea  # noqa: E402
import release_e2e  # noqa: E402
import required_settings  # noqa: E402


def git(cwd, *args):
    cmd = ["git", "-c", "user.name=t", "-c", "user.email=t@local", *args]
    return subprocess.run(cmd, cwd=cwd, check=True, capture_output=True, text=True).stdout.strip()


REAL_STATE = deploy.migration_state


@pytest.fixture
def world(tmp_path, monkeypatch):
    git(tmp_path, "init", "-q", "--bare", "-b", "main", "gitops.git")
    git(tmp_path, "init", "-q", "--bare", "-b", "main", "builds.git")
    for name in ("gitops.git", "builds.git"):
        git(tmp_path / name, "config", "receive.autogc", "false")
    root = tmp_path / "agora"
    settings = root / "infra/gitops/envs/dev"
    (settings / "services").mkdir(parents=True)
    (settings / "stores.yaml").write_text("stores: '{pg.yaml}'\n")
    (settings / "state.yaml").write_text("running: true\n")
    for name in ("audit", "promotion", "referral", "gateway"):
        (settings / f"services/{name}.yaml").write_text("env: {}\n")
    for path in ("contexts/audit/audit", "contexts/growth/promotion", "contexts/growth/referral", "edge/gateway"):
        (root / path).mkdir(parents=True)
        (root / path / "main.go").write_text("1")
    shutil.copy(ROOT / "units.yaml", root)
    git(root, "init", "-q", "-b", "main")
    save(root)
    units = ae.unit_map(ROOT)
    monkeypatch.setattr(ae, "unit_map", lambda src=None: units)
    monkeypatch.setattr(gitea, "remote", lambda repo: str(tmp_path / f"{repo}.git"))
    monkeypatch.setattr(gitea, "SECRET", tmp_path / "password")
    monkeypatch.setattr(deploy, "refresh", lambda: None)
    monkeypatch.setattr(deploy, "add_secrets", lambda root, env: None)
    monkeypatch.setattr(deploy, "stores_problem", lambda env, doc: "")
    monkeypatch.setattr(required_settings, "missing", lambda root, unit, env, service: [])
    monkeypatch.setattr(ae, "image_exists", lambda repo, tag: True)
    monkeypatch.setattr("envlib.cluster.IMAGES_LOCK", tmp_path / "images.lock")
    monkeypatch.setattr("old_images.old_ones", lambda: pytest.fail("a test looks for old images on this machine"))
    monkeypatch.setattr(deploy, "migration_state", lambda env, database: ("1", False))
    monkeypatch.setattr(release_e2e, "check", lambda root, env, docs, running, stop_if=None: "")
    put_stores(status="healthy")
    return root


def put_stores(env="dev", **doc):
    def change(tree):
        file = tree / f"envs/{env}/releases/platform.yaml"
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_text(yaml.safe_dump({"context": "platform", "commit": "none", "configRevision": "none", "stores": "{pg.yaml}", **doc}))

    gitea.write("stores", change)


def turn(value, env="dev"):
    gitea.write(f"turned {value}", lambda tree: (tree / f"envs/{env}/state.yaml").write_text(f"running: {value}\n"))


def state(root, env="dev"):
    return yaml.safe_load(git(bare(root), "show", f"main:envs/{env}/state.yaml"))


def subject(root):
    return git(bare(root), "log", "-1", "--format=%s")


@pytest.fixture
def steps(world, monkeypatch):
    seen = {"runs": [], "built": [], "fail": {}, "waited": 0, "waits": [], "e2e": [], "red": []}

    def build(root, targets, commit, addresses):
        seen["built"] += targets
        seen["runs"].append(sorted(targets))
        code = {s: f"sha-{s}-{(root / PATHS[s] / 'main.go').read_text()}" for s in targets}
        return {s: {env: dict.fromkeys(("tag", "migrateTag"), code[s] + (f"-{env}-{commit[:4]}" if s == "admin" else "")) for env in envs} for s, envs in targets.items()}

    def wait(env, docs, timeout, on=True):
        seen["waited"] += 1
        seen["waits"].append((subject(world), sorted(docs), on))
        return seen["fail"].pop(seen["waited"], {})

    monkeypatch.setattr(ci, "build", build)
    monkeypatch.setattr(deploy, "wait", wait)

    def check(root, env, docs, running, stop_if=None):
        seen["e2e"].append((env, sorted(docs), sorted(running), subject(world)))
        return seen["red"].pop(0) if seen["red"] else ""

    monkeypatch.setattr(release_e2e, "check", check)
    return seen


PATHS = {"audit": "contexts/audit/audit", "promotion": "contexts/growth/promotion", "referral": "contexts/growth/referral", "gateway": "edge/gateway"}


def green(root, *names, again=False):
    for name in names:
        services = sorted(s for s in deploy.releases(root)[name] if deploy.environments_of(root, s))
        ci.run(root, name, services, again)


def ship(env, names, root, **kw):
    green(root, *(n for n in names if n != "platform"))
    deploy.deploy(env, names, root=root, **kw)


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


def release(root, name, env="dev"):
    return yaml.safe_load(git(bare(root), "show", f"main:envs/{env}/releases/{name}.yaml"))


def tags(root, name, key="tag", env="dev"):
    return {s["name"]: s[key] for s in release(root, name, env)["services"]}


def commits(root):
    return int(git(bare(root), "rev-list", "--count", "main"))


def test_a_release_names_the_services_and_the_settings_of_one_context(world, steps):
    ship("dev", ["growth"], root=world)
    doc = release(world, "growth")
    assert doc["context"] == "growth" and doc["status"] == "healthy"
    assert doc["commit"] == git(world, "rev-parse", "HEAD")
    assert doc["services"] == [
        {"name": "promotion", "tag": "sha-promotion-1", "migrateTag": "sha-promotion-1"},
        {"name": "referral", "tag": "sha-referral-1", "migrateTag": "sha-referral-1"},
    ]
    assert git(bare(world), "ls-tree", "--name-only", "main:envs/dev/releases") == "growth.yaml\nplatform.yaml"
    assert release(world, "platform")["commit"] == "none"
    assert git(bare(world), "log", "-1", "--format=%s", doc["configRevision"]).startswith("gitops: publish")


def test_changed_settings_reach_only_the_context_that_is_released(world, steps):
    ship("dev", ["audit", "growth"], root=world)
    audit, growth = release(world, "audit"), release(world, "growth")
    (world / "infra/gitops/envs/dev/services/audit.yaml").write_text("env: { A: b }\n")
    save(world)
    gitea.publish(world)
    assert (release(world, "audit"), release(world, "growth")) == (audit, growth)
    ship("dev", ["audit"], root=world)
    assert release(world, "audit")["configRevision"] != audit["configRevision"]
    assert release(world, "growth") == growth


def test_a_release_file_does_not_count_as_a_setting(world, steps):
    ship("dev", ["audit"], root=world)
    first = release(world, "audit")["configRevision"]
    ship("dev", ["edge"], root=world)
    assert release(world, "edge")["configRevision"] == first


def test_contexts_released_together_are_one_commit(world, steps):
    gitea.publish(world)
    before = commits(world)
    ship("dev", ["platform", "audit", "growth"], root=world)
    assert commits(world) == before + 2
    assert git(bare(world), "log", "-2", "--format=%s").split("\n") == [
        "dev: platform audit growth healthy", "dev: release platform audit growth"]
    assert len(git(bare(world), "show", "--name-only", "--format=", "main~1").split()) == 3
    assert release(world, "platform")["stores"] == "{pg.yaml}"


@pytest.mark.parametrize("env,name,message", [
    ("dev", "storefront", "unknown context storefront"),
    ("dev", "messaging", "messaging has no settings in envs/dev/services"),
    ("dev", "ai", "ai has no settings in envs/dev/services"),
    ("prod", "audit", "unknown environment prod"),
])
def test_an_unknown_target_changes_nothing(world, steps, env, name, message):
    gitea.publish(world)
    before = commits(world)
    with pytest.raises(SystemExit, match=message):
        deploy.deploy(env, ["audit", name], root=world)
    assert commits(world) == before and steps["runs"] == []


def test_only_changed_services_are_built(world, steps):
    ship("dev", ["growth"], root=world)
    assert (steps["runs"], steps["built"]) == ([["promotion", "referral"]], ["promotion", "referral"])
    edit(world, "audit", "2")
    edit(world, "referral", "docs", name="README.md")
    edit(world, "promotion", "2")
    ship("dev", ["growth"], root=world)
    assert (steps["runs"][1:], steps["built"][2:]) == ([["promotion"]], ["promotion"])
    assert tags(world, "growth") == {"promotion": "sha-promotion-2", "referral": "sha-referral-1"}


@pytest.mark.parametrize("name", ["README.md", "FEATURES.yaml"])
def test_a_file_that_is_not_code_tests_and_builds_nothing(world, steps, name):
    ship("dev", ["growth"], root=world)
    edit(world, "referral", "text", name=name)
    ship("dev", ["growth"], root=world)
    assert (steps["runs"], steps["built"]) == ([["promotion", "referral"]], ["promotion", "referral"])


def test_uncommitted_code_is_refused(world, steps):
    green(world, "audit")
    (world / PATHS["audit"] / "main.go").write_text("dirty")
    before = commits(world)
    for act in (lambda: green(world, "audit", again=True), lambda: deploy.deploy("dev", ["audit"], root=world)):
        with pytest.raises(SystemExit, match="uncommitted changes"):
            act()
    assert (steps["built"], commits(world)) == (["audit"], before)


def build_of(root, name):
    found = subprocess.run(["git", "show", f"main:{name}.yaml"], cwd=root.parent / "builds.git", capture_output=True, text=True)
    return yaml.safe_load(found.stdout) if found.returncode == 0 else None


def test_the_ci_keeps_a_build_and_releases_nothing(world, steps):
    before = commits(world)
    green(world, "growth")
    first = git(world, "rev-parse", "HEAD")
    assert build_of(world, "growth") == {"context": "growth", "commit": first, "services": [
        {"name": s, "images": {"dev": dict.fromkeys(("tag", "migrateTag"), f"sha-{s}-1")}} for s in ("promotion", "referral")]}
    edit(world, "referral", "2")
    green(world, "growth")
    assert [s["images"]["dev"]["tag"] for s in build_of(world, "growth")["services"]] == ["sha-promotion-1", "sha-referral-2"]
    assert (commits(world), steps["waited"]) == (before, 0)
    kept = git(world.parent / "builds.git", "rev-parse", "main")
    green(world, "growth")
    assert git(world.parent / "builds.git", "rev-parse", "main") == kept and len(steps["runs"]) == 2
    green(world, "growth", again=True)
    assert steps["runs"][2:] == [["promotion", "referral"]]


def test_a_release_without_a_green_build_is_refused(world, steps):
    gitea.publish(world)
    for prepare in (lambda: None, lambda: ship("dev", ["growth", "audit"], root=world) or edit(world, "promotion", "2")):
        prepare()
        runs = list(steps["runs"])
        said = refused(world, r"no green build of .*growth \(promotion.*workflow ci", deploy.deploy, "dev", ["audit", "growth"])
        assert steps["runs"] == runs and ("audit" in said) == (not runs)
    save_docs(world)
    deploy.deploy("dev", ["audit"], root=world)
    assert release(world, "audit")["commit"] == git(world, "rev-parse", "HEAD")


def test_a_file_that_moves_away_is_a_change(world, steps):
    code = "\n".join(f"line {n}" for n in range(20))
    edit(world, "referral", code, name="shared.go")
    green(world, "growth", "audit")
    git(world, "mv", f"{PATHS['referral']}/shared.go", f"{PATHS['audit']}/shared.go")
    save(world)
    refused(world, r"no green build of audit \(audit\), growth \(referral\)", deploy.deploy, "dev", ["audit", "growth"])


def test_a_build_of_another_branch_does_not_count(world, steps):
    green(world, "audit")
    git(world, "checkout", "-q", "-b", "trial")
    edit(world, "audit", "trial")
    green(world, "audit")
    git(world, "checkout", "-q", "main")
    save_docs(world)
    deploy.deploy("dev", ["audit"], root=world)
    assert tags(world, "audit") == {"audit": "sha-audit-1"}
    edit(world, "audit", "2")
    refused(world, "no green build of audit", deploy.deploy, "dev", ["audit"])
    ship("dev", ["audit"], root=world)
    assert tags(world, "audit") == {"audit": "sha-audit-2"}


def test_a_new_environment_needs_a_new_build(world, steps):
    ship("dev", ["audit"], root=world)
    shutil.copytree(world / "infra/gitops/envs/dev", world / "infra/gitops/envs/staging")
    save(world)
    refused(world, "no green build of audit", deploy.deploy, "dev", ["audit"])
    green(world, "audit")
    assert list(build_of(world, "audit")["services"][0]["images"]) == ["dev", "staging"]


def test_every_environment_has_an_image_name_of_its_own():
    for env in deploy.environments(ROOT):
        values = yaml.safe_load((ROOT / f"infra/gitops/envs/{env}/values.yaml").read_text())
        assert values["global"]["registry"] == f"localhost:5001/{env}"


def test_a_failing_build_stops_the_release(world, steps, monkeypatch):
    ship("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    before = commits(world)

    def red(root, targets, commit, addresses):
        raise SystemExit("ci: build failed: audit")

    monkeypatch.setattr(ci, "build", red)
    with pytest.raises(SystemExit, match="build failed: audit"):
        ship("dev", ["audit"], root=world)
    assert commits(world) == before and steps["built"] == ["audit"]


@pytest.fixture
def images(world, monkeypatch):
    seen = {"built": []}
    inputs = {"agora-promotion": PATHS["promotion"], "agora-referral": PATHS["referral"], "agora-gateway": PATHS["gateway"],
              "agora-audit": PATHS["audit"], "agora-growth-migrations": "contexts/growth/migrations", "agora-audit-migrations": "contexts/audit/migrations"}

    def push_image(ref, repo):
        env, repo = repo.split("/")
        seen["built"].append(repo)
        assert env == "dev"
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
    monkeypatch.setattr(deploy, "wait", lambda env, docs, timeout, on=True: {})
    return seen


RECIPE = "infra/docker/migrations.Dockerfile"


def test_an_sql_change_releases_a_new_migration_image(world, images):
    ship("dev", ["growth"], root=world)
    assert images["built"] == ["agora-promotion", "agora-growth-migrations", "agora-referral"]
    before, migrated = tags(world, "growth"), tags(world, "growth", "migrateTag")
    assert migrated == {"promotion": "agora-growth-migrations-aar", "referral": "agora-growth-migrations-aar"}
    images["built"].clear()
    (world / "contexts/growth/migrations/promotion/0002_more.up.sql").write_text("b")
    save(world)
    ship("dev", ["growth"], root=world)
    assert images["built"] == ["agora-promotion", "agora-growth-migrations"]
    assert tags(world, "growth") == before
    assert tags(world, "growth", "migrateTag") == {
        "promotion": "agora-growth-migrations-abar", "referral": migrated["referral"]}


def test_a_rollback_past_new_sql_is_refused(world, images):
    ship("dev", ["audit", "growth"], root=world)
    edit(world, "promotion", "2")
    ship("dev", ["audit", "growth"], root=world)
    (world / "contexts/growth/migrations/promotion/0002_more.up.sql").write_text("b")
    save(world)
    ship("dev", ["growth"], root=world)
    save_docs(world)
    ship("dev", ["growth"], root=world)
    before = commits(world)
    with pytest.raises(SystemExit, match="only the SQL of growth differs"):
        deploy.rollback("dev", ["growth"], root=world)
    assert commits(world) == before


def test_a_changed_recipe_builds_every_migration_image_again(world, images):
    ship("dev", ["audit", "growth"], root=world)
    (world / RECIPE).write_text("s")
    save(world)
    ship("dev", ["audit", "growth"], root=world)
    assert tags(world, "audit", "migrateTag") == {"audit": "agora-audit-migrations-as"}
    assert tags(world, "growth", "migrateTag") == dict.fromkeys(("promotion", "referral"), "agora-growth-migrations-aas")


def test_a_service_without_a_database_gets_no_migration_image(world, images):
    ship("dev", ["edge"], root=world)
    assert images["built"] == ["agora-gateway"]
    assert tags(world, "edge", "migrateTag") == tags(world, "edge")


def test_the_images_of_a_run_wait_for_the_build_lock_once(monkeypatch, tmp_path):
    units, seen, pushed = ae.unit_map(ROOT), [], []
    monkeypatch.setattr(ae, "unit_map", lambda src=None: units)
    monkeypatch.setattr(ae, "gen_stubs", lambda root, path: None)
    monkeypatch.setattr(ae, "push_image", lambda ref, repo: pushed.append(repo) or f"sha-{ref}")
    monkeypatch.setattr(ae, "run", lambda cmd, **kw: seen.append([str(c) for c in cmd]))
    tags = ci.build(tmp_path, {"audit": ["dev", "staging"], "promotion": ["dev", "staging"]}, "0123456789abcdef", {})
    assert tags == {name: {env: {"tag": f"sha-agora-{name}:0123456789ab", "migrateTag": f"sha-agora-{context}-migrations:0123456789ab"} for env in ("dev", "staging")}
                    for name, context in (("audit", "audit"), ("promotion", "growth"))}
    assert sorted(pushed) == sorted(f"{env}/agora-{image}" for env in ("dev", "staging") for image in ("audit", "audit-migrations", "promotion", "growth-migrations"))
    locked = [c for c in seen if c[0].endswith("buildlock.sh")]
    assert len(locked) == 1
    assert locked[0][-1].count("docker build") == 4 and "UNIT=contexts/growth/promotion " in locked[0][-1]
    assert "-f infra/docker/migrations.Dockerfile --build-arg UNIT=contexts/growth/migrations " in locked[0][-1]


def test_the_same_code_gives_the_same_image(monkeypatch, tmp_path):
    units, seen = ae.unit_map(ROOT), []
    monkeypatch.setattr(ae, "unit_map", lambda src=None: units)
    monkeypatch.setattr(ae, "gen_stubs", lambda root, path: None)
    monkeypatch.setattr(ae, "push_image", lambda ref, repo: ref)
    monkeypatch.setattr(ae, "run", lambda cmd, **kw: seen.append([str(c) for c in cmd]))
    ci.build(tmp_path, {"audit": ["dev"]}, "0123456789abcdef", {})
    (script,) = [c[-1] for c in seen if c[0].endswith("buildlock.sh")]
    assert all(c.startswith("docker build -q --provenance=false --build-arg SOURCE_DATE_EPOCH=0 -t ") for c in script.split(" && "))
    assert "&& touch -t 197001010000 /out/*\n" in (ROOT / "infra/docker/go.Dockerfile").read_text()
    build, final = (ROOT / RECIPE).read_text().split("\nFROM ")
    assert build.rstrip().endswith("&& find /out -exec touch -t 197001010000 {} +")
    assert [line for line in final.splitlines() if line.startswith("COPY ")] == ["COPY --from=build /out/ /"]


def test_a_missing_secret_stops_the_release(world, steps, monkeypatch):
    green(world, "audit")
    gitea.publish(world)
    before, seen = commits(world), []

    def fail(root, env):
        seen.append((root, env))
        raise SystemExit("deploy: the secrets of dev are not complete")

    monkeypatch.setattr(deploy, "add_secrets", fail)
    with pytest.raises(SystemExit, match="not complete"):
        deploy.deploy("dev", ["audit"], root=world)
    assert (seen, commits(world)) == ([(world, "dev")], before)


@pytest.mark.parametrize("code", [1, 0])
def test_the_secrets_script_of_the_checkout_runs_for_the_environment(monkeypatch, tmp_path, code):
    calls = []
    monkeypatch.setattr(subprocess, "call", lambda cmd, **kw: calls.append(cmd) or code)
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


def staging(root, address):
    shutil.copytree(root / "infra/gitops/envs/dev", root / "infra/gitops/envs/staging")
    (root / ADMIN.replace("/dev/", "/staging/")).write_text(yaml.safe_dump({"build": {"NEXT_PUBLIC_APP_ENV": "staging", "NEXT_PUBLIC_GATEWAY_URL": address}}))
    save(root)


def test_a_web_app_is_built_with_the_addresses_of_its_environment(world, monkeypatch):
    web_app(world, "https://api.dev.localtest.me/a b")
    staging(world, "https://api.staging.localtest.me")
    stubs, seen = [], []
    monkeypatch.setattr(ae, "gen_stubs", lambda root, path: stubs.append(path))
    monkeypatch.setattr(ae, "push_image", lambda ref, repo: f"{repo} from {ref}")
    monkeypatch.setattr(ae, "run", lambda cmd, **kw: seen.append([str(c) for c in cmd]))
    addresses = {env: ci.addresses_of(world, env, ["audit", "promotion", "admin"]) for env in ("dev", "staging")}
    built = ci.build(world, dict.fromkeys(("audit", "promotion", "admin"), ["dev", "staging"]), "0123456789abcdef", addresses)
    assert built["admin"] == {env: dict.fromkeys(("tag", "migrateTag"), f"{env}/agora-admin from agora-admin:0123456789ab-{env}") for env in ("dev", "staging")}
    (script,) = [c[-1] for c in seen if c[0].endswith("buildlock.sh")]
    commands = [c for c in script.split(" && ") if "agora-admin:" in c]
    assert commands == [
        f"docker build -q --provenance=false --build-arg SOURCE_DATE_EPOCH=0 -t agora-admin:0123456789ab-{env} -f apps/admin/Dockerfile --build-arg NEXT_PUBLIC_APP_ENV={env} "
        f"--build-arg {address} ." for env, address in (("dev", "'NEXT_PUBLIC_GATEWAY_URL=https://api.dev.localtest.me/a b'"),
                                                        ("staging", "NEXT_PUBLIC_GATEWAY_URL=https://api.staging.localtest.me"))]
    assert "NEXT_PUBLIC" not in script.replace(commands[0], "").replace(commands[1], "")
    assert len(script.split(" && ")) == 6 and stubs == [PATHS["promotion"], "apps/admin"]


def test_a_web_app_without_an_address_is_refused(world, steps):
    web_app(world)
    staging(world, "")
    with pytest.raises(SystemExit, match="admin.*NEXT_PUBLIC_GATEWAY_URL.*envs/staging/services/admin.yaml"):
        green(world, "admin")
    assert (steps["runs"], steps["built"], build_of(world, "admin")) == ([], [], None)


def test_every_web_app_of_an_environment_has_its_addresses():
    found = {}
    for stores in (ROOT / "infra/gitops/envs").glob("*/stores.yaml"):
        services = [f.stem for f in (stores.parent / "services").glob("*.yaml")]
        found[stores.parent.name] = ci.addresses_of(ROOT, stores.parent.name, services)
    assert found["dev"]["admin"]["NEXT_PUBLIC_GATEWAY_URL"] == "https://api.dev.localtest.me"


def test_a_changed_address_builds_only_the_web_app_again(world, steps, monkeypatch):
    monkeypatch.setitem(PATHS, "admin", "apps/admin")
    web_app(world)
    ship("dev", ["admin", "audit"], root=world)
    ship("dev", ["admin", "audit"], root=world)
    assert steps["built"] == ["admin", "audit"]
    web_app(world, "https://api.other.localtest.me")
    (world / "infra/gitops/envs/dev/services/audit.yaml").write_text("env: { A: b }\n")
    save(world)
    ship("dev", ["admin", "audit"], root=world)
    assert steps["built"] == ["admin", "audit", "admin"]
    staging(world, "https://api.staging.localtest.me")
    ship("dev", ["admin", "audit"], root=world)
    other = world / ADMIN.replace("/dev/", "/staging/")
    other.write_text(other.read_text().replace("api.staging", "api.moved"))
    (world / "infra/gitops/envs/staging/services/audit.yaml").write_text("env: { A: b }\n")
    save(world)
    steps["built"].clear()
    ship("dev", ["admin", "audit"], root=world)
    assert steps["built"] == ["admin"]


def test_a_web_app_has_no_image_for_a_staging_that_is_off(world, steps, monkeypatch):
    monkeypatch.setitem(PATHS, "admin", "apps/admin")
    web_app(world)
    staging(world, "https://api.staging.localtest.me")
    gitea.publish(world)
    turn("false", "staging")
    ship("dev", ["admin", "audit"], root=world)
    made = {name: list(build_of(world, name)["services"][0]["images"]) for name in ("admin", "audit")}
    assert made == {"admin": ["dev"], "audit": ["dev", "staging"]}
    green(world, "admin", "audit")
    ship("dev", ["admin", "audit"], root=world)
    assert steps["built"] == ["admin", "audit"]
    put_stores("staging", status="healthy")
    refused(world, "no image of admin for staging.*only while staging is on", deploy.deploy, "staging", ["admin"])
    turn("true", "staging")
    green(world, "admin", "audit")
    assert steps["built"] == ["admin", "audit", "admin"]
    assert list(build_of(world, "admin")["services"][0]["images"]) == ["dev", "staging"]


def test_a_release_to_dev_is_followed_by_one_e2e_of_its_contexts(world, steps):
    ship("dev", ["platform", "audit", "growth"], root=world)
    assert steps["e2e"] == [("dev", ["audit", "growth"], ["audit", "promotion", "referral"], "dev: platform audit growth healthy")]
    ship("dev", ["platform"], root=world)
    edit(world, "audit", "2")
    ship("dev", ["audit"], root=world)
    deploy.rollback("dev", ["audit"], root=world)
    assert len(steps["e2e"]) == 2


def test_a_red_e2e_in_dev_keeps_the_release(world, steps):
    ship("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    steps["red"] = ["test_a, test_b"]
    with pytest.raises(SystemExit, match="the e2e in dev is red: test_a, test_b; the release of audit stays in dev, fix it forward"):
        ship("dev", ["audit"], root=world)
    assert (tags(world, "audit"), release(world, "audit")["status"], subject(world)) == ({"audit": "sha-audit-2"}, "healthy", "dev: audit healthy")


def test_a_failed_release_returns_to_the_last_healthy_one(world, steps):
    ship("dev", ["audit", "growth"], root=world)
    good = {n: release(world, n) for n in ("audit", "growth")}
    edit(world, "audit", "2")
    edit(world, "promotion", "2")
    steps["fail"] = {2: {"promotion": "health Degraded"}}
    with pytest.raises(SystemExit, match="dev-promotion: health Degraded.*restored"):
        ship("dev", ["audit", "growth"], root=world)
    assert tags(world, "audit") == {"audit": "sha-audit-1"}
    assert tags(world, "growth") == {"promotion": "sha-promotion-1", "referral": "sha-referral-1"}
    assert release(world, "growth")["commit"] == good["growth"]["commit"]
    assert release(world, "growth")["status"] == "healthy"
    assert git(bare(world), "log", "-2", "--format=%s").split("\n") == ["dev: audit growth restored", "dev: restore audit growth"]


def test_after_a_failed_release_the_same_build_is_released_again(world, steps):
    ship("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    steps["fail"] = {2: {"audit": "health Degraded"}}
    with pytest.raises(SystemExit):
        ship("dev", ["audit"], root=world)
    deploy.deploy("dev", ["audit"], root=world)
    assert (steps["runs"], steps["built"]) == ([["audit"]] * 2, ["audit"] * 2)
    assert tags(world, "audit") == {"audit": "sha-audit-2"}


def test_a_first_release_that_fails_has_nothing_to_restore(world, steps):
    steps["fail"] = {1: {"audit": "no Application yet"}}
    with pytest.raises(SystemExit, match="no healthy release to restore"):
        ship("dev", ["audit"], root=world)
    assert release(world, "audit")["status"] == "pending"


def test_a_failed_group_removes_a_context_that_was_never_healthy(world, steps):
    ship("dev", ["growth"], root=world)
    good = release(world, "growth")
    edit(world, "promotion", "2")
    steps["fail"] = {2: {"gateway": "health Degraded"}}
    with pytest.raises(SystemExit, match="dev-gateway: health Degraded; growth restored; edge removed, because it was never healthy in dev"):
        ship("dev", ["growth", "edge"], root=world)
    assert git(bare(world), "ls-tree", "--name-only", "main:envs/dev/releases") == "growth.yaml\nplatform.yaml"
    assert (tags(world, "growth"), release(world, "growth")["commit"]) == ({s["name"]: s["tag"] for s in good["services"]}, good["commit"])
    assert git(bare(world), "show", "--name-only", "--format=%s", "main~1").split("\n") == [
        "dev: restore growth", "", "envs/dev/releases/edge.yaml", "envs/dev/releases/growth.yaml"]
    ship("dev", ["edge"], root=world)
    assert release(world, "edge")["status"] == "healthy"


def test_stores_that_were_never_healthy_are_not_removed(world, steps):
    ship("dev", ["audit"], root=world)
    gitea.write("remove", lambda tree: (tree / "envs/dev/releases/platform.yaml").unlink())
    steps["fail"] = {2: {"platform": "health Degraded"}}
    with pytest.raises(SystemExit, match="no healthy release to restore for platform"):
        ship("dev", ["platform", "audit"], root=world)
    assert release(world, "platform")["status"] == "pending"


def test_a_rollback_keeps_the_newest_migrations(world, steps):
    ship("dev", ["growth"], root=world)
    edit(world, "promotion", "2")
    ship("dev", ["growth"], root=world)
    deploy.rollback("dev", ["growth"])
    assert tags(world, "growth") == {"promotion": "sha-promotion-1", "referral": "sha-referral-1"}
    assert tags(world, "growth", "migrateTag") == {"promotion": "sha-promotion-2", "referral": "sha-referral-1"}
    assert release(world, "growth")["status"] == "healthy"
    assert len(steps["runs"]) == 2


def test_a_rollback_after_a_restore_goes_to_the_release_before_it(world, steps):
    ship("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    ship("dev", ["audit"], root=world)
    edit(world, "audit", "3")
    steps["fail"] = {3: {"audit": "health Degraded"}}
    with pytest.raises(SystemExit, match="restored"):
        ship("dev", ["audit"], root=world)
    assert (tags(world, "audit"), tags(world, "audit", "migrateTag")) == ({"audit": "sha-audit-2"}, {"audit": "sha-audit-3"})
    deploy.rollback("dev", ["audit"], root=world)
    assert (tags(world, "audit"), tags(world, "audit", "migrateTag")) == ({"audit": "sha-audit-1"}, {"audit": "sha-audit-3"})


@pytest.mark.parametrize("reason,kept", [("health Degraded", "2"), ("OutOfSync: migrate failed", "1")])
def test_a_restore_keeps_new_migrations_only_when_they_ran(world, steps, reason, kept):
    ship("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    steps["fail"] = {2: {"audit": reason}}
    with pytest.raises(SystemExit):
        ship("dev", ["audit"], root=world)
    assert tags(world, "audit", "migrateTag") == {"audit": f"sha-audit-{kept}"}


def test_a_rollback_without_an_earlier_release_changes_nothing(world, steps):
    ship("dev", ["audit"], root=world)
    before = commits(world)
    with pytest.raises(SystemExit, match="audit has no earlier healthy release"):
        deploy.rollback("dev", ["audit"])
    assert commits(world) == before


def test_a_removed_release_file_starts_the_history_again(world, steps):
    ship("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    ship("dev", ["audit"], root=world)
    gitea.write("remove", lambda tree: (tree / "envs/dev/releases/audit.yaml").unlink())
    edit(world, "audit", "3")
    ship("dev", ["audit"], root=world)
    with pytest.raises(SystemExit, match="audit has no earlier healthy release"):
        deploy.rollback("dev", ["audit"])


def parameters(tag, migrate_tag, running="true"):
    return [{"name": "images.agora-audit", "value": tag}, {"name": "migrate.tag", "value": migrate_tag}, {"name": "running", "value": running}]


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


def test_a_release_is_not_healthy_while_its_environment_is_off(cluster):
    off = application(spec__sources__1__helm={"parameters": parameters("sha-2", "sha-m2", "false")})
    off["status"]["sync"]["comparedTo"] = {"sources": off["spec"]["sources"]}
    unknown = application(spec__sources__1__helm={"parameters": parameters("sha-2", "sha-m2")[:2]})
    unknown["status"]["sync"]["comparedTo"] = {"sources": unknown["spec"]["sources"]}
    for app in (off, unknown):
        assert deploy.problem(app, "rev2", "sha-2", "sha-m2") == "waits for the switch"
    assert deploy.problem(off, "rev2", "sha-2", "sha-m2", on=False) == ""
    assert deploy.problem(application(), "rev2", "sha-2", "sha-m2", on=False) == "waits for the switch"
    cluster["apps"] = [off]
    assert deploy.wait("dev", AUDIT, 0.05) == {"audit": "waits for the switch"}
    assert deploy.wait("dev", AUDIT, 5, False) == {}


def test_a_switch_does_not_count_as_a_setting(world, steps):
    ship("dev", ["audit"], root=world)
    first = release(world, "audit")["configRevision"]
    turn("false")
    ship("dev", ["edge"], root=world)
    assert release(world, "edge")["configRevision"] == first


def test_switching_on_waits_until_everything_is_healthy(world, steps):
    ship("dev", ["audit", "growth"], root=world)
    turn("false")
    before = commits(world)
    deploy.switch("dev", True, root=world)
    assert (commits(world), subject(world), state(world)) == (before + 1, "dev: on", {"running": True})
    assert steps["waits"][-1] == ("dev: on", ["audit", "growth", "platform"], True)
    turn("false")
    steps["fail"] = {steps["waited"] + 1: {"promotion": "health Degraded"}}
    with pytest.raises(SystemExit, match="dev-promotion: health Degraded"):
        deploy.switch("dev", True, root=world)


def broken(service, number):
    return f"migration of {service} failed: database {service}_db is dirty at version {number}"


@pytest.fixture
def switched(world, steps, monkeypatch):
    seen = {"clock": 0, "asked": [], "states": {}, "refreshed": 0}

    def read(env, database):
        seen["asked"].append((env, database, state(world)["running"]))
        answers = seen["states"].get(database, [("1", False)])
        return answers.pop(0) if len(answers) > 1 else answers[0]

    def sleep(seconds):
        seen["clock"] += seconds

    ship("dev", ["audit", "growth", "edge"], root=world)
    monkeypatch.setattr(deploy, "migration_state", read)
    monkeypatch.setattr(deploy, "migrating", lambda env, service: False)
    monkeypatch.setattr(deploy, "running_pods", lambda env: [])
    monkeypatch.setattr(deploy, "refresh", lambda: seen.update(refreshed=seen["refreshed"] + 1))
    monkeypatch.setattr(deploy.time, "sleep", sleep)
    monkeypatch.setattr(deploy.time, "time", lambda: seen["clock"])
    return seen


def test_switching_off_warns_about_a_dirty_database(world, switched, capsys):
    switched["states"] = {"audit_db": [("2", True)], "referral_db": [("", None)]}
    deploy.switch("dev", False, root=world)
    out = capsys.readouterr().out
    assert state(world) == {"running": False} and "dev is off" in out
    assert broken("audit", 2) in out and "docs/runbooks/failed-migration.md" in out
    assert "the version of referral_db is not known" in out and "promotion" not in out
    assert switched["asked"] and all(asked[2] for asked in switched["asked"])
    switched["asked"].clear()
    deploy.switch("dev", False, root=world)
    assert switched["asked"] == [] and "dirty" not in capsys.readouterr().out


def test_switching_off_without_a_dirty_database_warns_about_nothing(world, switched, capsys):
    deploy.switch("dev", False, root=world)
    assert "warning" not in capsys.readouterr().out


def test_switching_on_names_a_dirty_database(world, steps, switched):
    turn("false")
    waited = len(steps["waits"])
    switched["states"] = {"audit_db": [("", None), ("", None), ("2", True)], "promotion_db": [("", None), ("5", True)], "referral_db": [("", None), ("1", False)]}
    with pytest.raises(SystemExit) as stopped:
        deploy.switch("dev", True, root=world, timeout=240)
    message = str(stopped.value)
    assert broken("audit", 2) in message and broken("promotion", 5) in message and "docs/runbooks/failed-migration.md" in message
    assert "audit, promotion do not come back" in message and "referral" not in message
    assert state(world) == {"running": True} and switched["refreshed"] == 1
    assert all(asked[2] for asked in switched["asked"])
    assert switched["clock"] < 10 and len(steps["waits"]) == waited


def test_switching_on_waits_for_a_migration_that_still_runs(world, steps, switched, monkeypatch):
    turn("false")
    switched["states"] = {"audit_db": [("2", True), ("2", True), ("2", False)]}
    monkeypatch.setattr(deploy, "migrating", lambda env, service: True)
    deploy.switch("dev", True, root=world)
    assert steps["waits"][-1] == ("dev: on", ["audit", "edge", "growth", "platform"], True)
    turn("false")
    switched["states"] = {"audit_db": [("2", True)]}
    answers = [True, False]
    monkeypatch.setattr(deploy, "migrating", lambda env, service: answers.pop(0))
    with pytest.raises(SystemExit, match="audit_db is dirty at version 2"):
        deploy.switch("dev", True, root=world)


def test_a_migration_that_ends_between_two_questions_is_not_dirty(world, steps, switched, monkeypatch):
    turn("false")
    states = {"audit_db": ("3", True)}
    monkeypatch.setattr(deploy, "migration_state", lambda env, database: states.get(database, ("1", False)))
    monkeypatch.setattr(deploy, "migrating", lambda env, service: states.update(audit_db=("3", False)) or False)
    deploy.switch("dev", True, root=world)
    assert steps["waits"][-1][0] == "dev: on"
    states["audit_db"] = ("4", True)
    deploy.need_clean(world, "dev", ["audit"], False)
    monkeypatch.setattr(deploy, "migrating", lambda env, service: states.update(audit_db=("", None)) or False)
    states["audit_db"] = ("4", True)
    with pytest.raises(SystemExit, match="the version of audit_db is not known"):
        deploy.need_clean(world, "dev", ["audit"], False)


def test_switching_on_names_a_database_that_gets_dirty_later(world, steps, switched, monkeypatch):
    turn("false")
    switched["states"] = {"audit_db": [("", None), ("", None), ("3", True)], "referral_db": [("1", False), ("1", False), ("", None)],
                          "promotion_db": [("1", False), ("1", False), ("6", True)]}
    steps["fail"] = {steps["waited"] + 1: {name: "sync Failed: one or more tasks" for name in ("audit", "referral")}}
    with pytest.raises(SystemExit, match="dev-audit: sync Failed") as stopped:
        deploy.switch("dev", True, root=world)
    message = str(stopped.value)
    assert broken("audit", 3) in message and "docs/runbooks/failed-migration.md" in message
    assert "the version of referral_db is not known" in message and "promotion" not in message


def test_switching_on_without_an_answer_of_postgres_names_what_is_not_healthy(world, steps, switched):
    turn("false")
    switched["states"] = {f"{name}_db": [("", None)] for name in ("audit", "promotion", "referral")}
    steps["fail"] = {steps["waited"] + 1: {"platform": "health Degraded"}}
    with pytest.raises(SystemExit, match="dev-platform: health Degraded") as stopped:
        deploy.switch("dev", True, root=world, timeout=60)
    assert 60 <= switched["clock"] < 70 and "dirty" not in str(stopped.value)


def test_switching_off_waits_until_no_pod_runs(world, steps, monkeypatch):
    ship("dev", ["audit"], root=world)
    before, asked = commits(world), []
    answers = [{"audit-1": "Running", "audit-migrate-1": "Succeeded"}, {"audit-1": "Pending"}, {"audit-migrate-1": "Succeeded", "old": "Failed"}]

    def kube(*args, **kw):
        asked.append(args)
        found = answers.pop(0) if len(answers) > 1 else answers[0]
        items = [{"metadata": {"name": name}, "status": {"phase": phase}} for name, phase in found.items()]
        return subprocess.CompletedProcess(args, 0, json.dumps({"items": items}), "")

    monkeypatch.setattr(ae, "kube", kube)
    monkeypatch.setattr(deploy.time, "sleep", lambda s: None)
    deploy.switch("dev", False, root=world)
    assert (commits(world), subject(world), state(world)) == (before + 1, "dev: off", {"running": False})
    assert steps["waits"][-1] == ("dev: off", ["audit", "platform"], False)
    assert len(asked) == 3 and all(args[:4] == ("-n", "agora-dev", "get", "pods") for args in asked)
    answers[:] = [{"audit-1": "Running", "other": "Succeeded"}]
    with pytest.raises(SystemExit, match="audit-1") as stopped:
        deploy.switch("dev", False, root=world, timeout=0.05)
    assert "other" not in str(stopped.value)


def test_switching_off_is_refused_while_a_release_is_pending(world, steps):
    steps["fail"] = {1: {"audit": "no Application yet"}}
    with pytest.raises(SystemExit):
        ship("dev", ["audit"], root=world)
    before = commits(world)
    with pytest.raises(SystemExit, match="audit.*pending"):
        deploy.switch("dev", False, root=world)
    assert (commits(world), state(world)) == (before, {"running": True})


@pytest.mark.parametrize("fails", [False, True])
def test_switching_off_is_refused_until_a_restore_is_done(world, steps, monkeypatch, fails):
    ship("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    fake, seen = deploy.wait, []

    def wait(env, docs, timeout, on=True):
        if subject(world) == "dev: restore audit":
            seen.append(release(world, "audit")["status"])
            with pytest.raises(SystemExit, match="audit is pending"):
                deploy.switch("dev", False, root=world)
        return fake(env, docs, timeout, on)

    monkeypatch.setattr(deploy, "wait", wait)
    steps["fail"] = {2: {"audit": "health Degraded"}, **({3: {"audit": "health Missing"}} if fails else {})}
    with pytest.raises(SystemExit, match="NOT restored: dev-audit: health Missing" if fails else "audit restored"):
        ship("dev", ["audit"], root=world)
    assert seen == ["pending"] and state(world) == {"running": True}
    assert (tags(world, "audit"), release(world, "audit")["status"]) == ({"audit": "sha-audit-1"}, "pending" if fails else "healthy")


@pytest.mark.parametrize("args,message", [
    (["prod", "--running", "off"], "unknown environment prod"),
    (["dev", "audit", "--running", "off"], None),
    (["dev", "--running", "off", "--rollback"], None),
    (["dev", "--running", "maybe"], None),
    (["dev"], None),
])
def test_a_wrong_switch_changes_nothing(world, steps, monkeypatch, args, message):
    monkeypatch.setattr(deploy, "running", lambda: True)
    before = commits(world)
    with pytest.raises(SystemExit, match=message):
        deploy.main(args)
    assert (commits(world), steps["waits"]) == (before, [])


def test_the_command_switches_an_environment(monkeypatch):
    seen = []
    monkeypatch.setattr(deploy, "running", lambda: True)
    monkeypatch.setattr(deploy, "switch", lambda env, on, timeout: seen.append((env, on, timeout)))
    deploy.main(["dev", "--running", "on"])
    deploy.main(["dev", "--running", "off", "--timeout", "9"])
    assert seen == [("dev", True, 240), ("dev", False, 9)]


@pytest.mark.parametrize("how", ["release", "rollback"])
def test_a_release_switches_its_environment_on_and_waits_for_the_stores(world, steps, how):
    ship("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    green(world, "audit")
    if how == "rollback":
        deploy.deploy("dev", ["audit"], root=world)
    turn("false")
    steps["waits"].clear()
    (deploy.deploy if how == "release" else deploy.rollback)("dev", ["audit"], root=world)
    assert steps["waits"] == [("dev: on", ["platform"], True), (f"dev: {how} audit", ["audit"], True)]
    assert (state(world), release(world, "audit")["status"]) == ({"running": True}, "healthy")
    turn("false")
    steps["waits"].clear()
    ship("dev", ["platform"], root=world)
    assert steps["waits"] == [("dev: release platform", ["platform"], True)]
    assert state(world) == {"running": True}


def test_stores_that_do_not_start_stop_the_release(world, steps):
    ship("dev", ["audit"], root=world)
    good = release(world, "audit")
    edit(world, "audit", "2")
    turn("false")
    steps["fail"] = {steps["waited"] + 1: {"platform": "health Degraded"}}
    with pytest.raises(SystemExit, match="dev-platform: health Degraded"):
        ship("dev", ["audit"], root=world)
    assert (release(world, "audit"), subject(world)) == (good, "dev: on")


@pytest.mark.parametrize("fails", [False, True])
def test_a_release_waits_for_stores_that_somebody_else_switched_on(world, steps, monkeypatch, fails):
    ship("dev", ["audit"], root=world)
    good = release(world, "audit")
    edit(world, "audit", "2")
    green(world, "audit")
    turn("false")
    steps["waits"].clear()
    monkeypatch.setattr(deploy, "stores_problem", lambda env, doc: "health Progressing")
    monkeypatch.setattr(deploy, "add_secrets", lambda root, env: turn("true"))
    if fails:
        steps["fail"] = {steps["waited"] + 1: {"platform": "health Degraded"}}
        with pytest.raises(SystemExit, match="dev-platform: health Degraded"):
            ship("dev", ["audit"], root=world)
        assert release(world, "audit") == good
        return
    ship("dev", ["audit"], root=world)
    assert [(docs, on) for _, docs, on in steps["waits"]] == [(["platform"], True), (["audit"], True)]
    assert steps["waits"][1][0] == "dev: release audit"


def test_a_release_is_not_written_into_an_environment_that_is_off(world, steps):
    ship("dev", ["audit"], root=world)
    doc = release(world, "audit")
    turn("false")
    before = commits(world)
    with pytest.raises(SystemExit, match="dev is off"):
        deploy.write_docs("dev", {"audit": {**doc, "status": "pending"}}, "release audit")
    assert commits(world) == before


def test_a_context_is_refused_while_the_stores_are_not_healthy(world, steps, monkeypatch):
    ship("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    ship("dev", ["audit"], root=world)
    edit(world, "audit", "3")
    runs = list(steps["runs"])

    def refused(reason):
        before = commits(world)
        for act in (deploy.deploy, deploy.rollback):
            with pytest.raises(SystemExit, match=f"platform is not healthy in dev: .*{reason}.*deploy.py dev platform"):
                act("dev", ["audit"], root=world)
        assert (commits(world), steps["runs"]) == (before, runs)

    monkeypatch.setattr(deploy, "stores_problem", lambda env, doc: "health Degraded")
    refused("health Degraded")
    put_stores(status="pending")
    steps["fail"] = {steps["waited"] + n: {"platform": "health Missing"} for n in (1, 2)}
    refused("pending.*health Missing")
    turn("false")
    refused("pending")
    gitea.write("remove", lambda tree: (tree / "envs/dev/releases/platform.yaml").unlink())
    refused("never released")
    ship("dev", ["platform", "audit"], root=world)
    assert tags(world, "audit") == {"audit": "sha-audit-3"}


@pytest.mark.parametrize("live", ["", "waits for the new settings"])
def test_a_pending_release_of_the_stores_counts_when_they_are_healthy(world, steps, monkeypatch, live):
    ship("dev", ["audit"], root=world)
    edit(world, "audit", "2")
    ship("dev", ["audit"], root=world)
    put_stores(status="pending")
    answers = [live]
    monkeypatch.setattr(deploy, "stores_problem", lambda env, doc: answers.pop() if answers else "")
    steps["waits"].clear()
    deploy.rollback("dev", ["audit"], root=world)
    assert tags(world, "audit") == {"audit": "sha-audit-1"}
    assert [docs for _, docs, _ in steps["waits"]] == ([["platform"]] if live else []) + [["audit"]]


REAL_MISSING = required_settings.missing


def test_a_missing_setting_stops_the_release(world, steps, monkeypatch):
    gitops = world / "infra/gitops"
    shutil.copytree(ROOT / "infra/gitops/envs/staging", gitops / "envs/staging")
    shutil.copytree(ROOT / "infra/gitops/services", gitops / "services")
    shutil.copy(ROOT / "infra/gitops/envs/common.yaml", gitops / "envs/common.yaml")
    for name in ("packages/go/pkg/config/groups.go", "edge/gateway/internal/config/config.go"):
        (world / name).parent.mkdir(parents=True)
        shutil.copy(ROOT / name, world / name)
    put_stores("staging", status="healthy")
    monkeypatch.setattr(deploy, "PROMOTED_FROM", {})
    monkeypatch.setattr(required_settings, "missing", REAL_MISSING)
    monkeypatch.setattr(deploy, "add_secrets", lambda root, env: steps["waits"].append("secrets"))
    save(world)
    green(world, "edge")
    deploy.deploy("staging", ["edge"], root=world)
    assert state(world, "staging") == {"running": True}
    (gitops / "envs/staging/services/gateway.yaml").write_text("env: { JWKS_URL: '' }\n")
    edit(world, "gateway", "2")
    before, seen = commits(world), (list(steps["runs"]), list(steps["built"]), list(steps["waits"]))
    with pytest.raises(SystemExit, match="gateway needs JWKS_URL, LOG_KEY_FP_SECRET"):
        deploy.deploy("staging", ["edge"], root=world)
    assert (commits(world), (steps["runs"], steps["built"], steps["waits"])) == (before, seen)


@pytest.fixture
def promoted(world, monkeypatch):
    shutil.copytree(world / "infra/gitops/envs/dev", world / "infra/gitops/envs/staging")
    contract(world, "referral", "1")
    put_stores("staging", status="healthy")
    seen = {"secrets": []}
    monkeypatch.setattr(deploy, "add_secrets", lambda root, env: seen["secrets"].append(env))
    return seen


def contract(root, package, text):
    file = root / f"contracts/platform/{package}/v1/{package}.proto"
    file.parent.mkdir(parents=True, exist_ok=True)
    file.write_text(text)
    return save(root)


def both(root, *names):
    ship("dev", list(names), root=root)
    deploy.deploy("staging", list(names), root=root)


def refused(root, message, act, *args):
    before = commits(root)
    with pytest.raises(SystemExit, match=message) as stopped:
        act(*args, root=root)
    assert commits(root) == before
    return str(stopped.value)


def test_a_promotion_copies_the_healthy_release_of_dev(world, steps, promoted):
    both(world, "audit", "growth")
    edit(world, "promotion", "2")
    ship("dev", ["growth"], root=world)
    edit(world, "promotion", "3")
    wanted, audit = release(world, "growth"), release(world, "audit", "staging")
    before, runs, built = commits(world), list(steps["runs"]), list(steps["built"])
    promoted["secrets"].clear()
    deploy.deploy("staging", ["growth"], root=world)
    assert release(world, "growth", "staging") == wanted
    assert tags(world, "growth") == {"promotion": "sha-promotion-2", "referral": "sha-referral-1"}
    assert (steps["runs"], steps["built"], promoted["secrets"]) == (runs, built, ["staging"])
    assert commits(world) == before + 2
    assert git(bare(world), "log", "-2", "--format=%s").split("\n") == ["staging: growth healthy", "staging: promote growth"]
    assert git(bare(world), "show", "main~1:envs/staging/releases/growth.yaml") == yaml.safe_dump({**wanted, "status": "pending"}, sort_keys=False, width=1000).strip()
    assert (release(world, "audit", "staging"), release(world, "growth")) == (audit, wanted)


def test_only_a_release_that_got_healthy_in_dev_is_promoted(world, steps, promoted):
    refused(world, "no healthy release of growth, edge in dev", deploy.deploy, "staging", ["growth", "edge"])
    ship("dev", ["growth"], root=world)
    good = release(world, "growth")
    gitea.write("later", lambda tree: (tree / "envs/dev/releases/growth.yaml").write_text(yaml.safe_dump({**good, "commit": "later", "status": "pending"})))
    deploy.deploy("staging", ["growth"], root=world)
    assert release(world, "growth", "staging") == good
    refused(world, "unknown context storefront", deploy.deploy, "staging", ["growth", "storefront"])


def test_a_version_that_dev_rolled_away_from_is_not_promoted(world, steps, promoted):
    both(world, "growth")
    edit(world, "promotion", "2")
    ship("dev", ["growth"], root=world)
    steps["fail"] = {steps["waited"] + 1: {"promotion": "health Progressing"}}
    with pytest.raises(SystemExit, match="rollback is not Healthy"):
        deploy.rollback("dev", ["growth"], root=world)
    message = "rollback of growth in dev did not get healthy.*deploy.py dev growth"
    refused(world, message, deploy.deploy, "staging", ["growth"])
    newer = {**release(world, "growth"), "configRevision": "newer"}
    del newer["rolledBackAt"]
    gitea.write("cut off", lambda tree: (tree / "envs/dev/releases/growth.yaml").write_text(yaml.safe_dump(newer)))
    refused(world, message, deploy.deploy, "staging", ["growth"])
    edit(world, "promotion", "3")
    ship("dev", ["growth"], root=world)
    deploy.rollback("dev", ["growth"], root=world)
    healthy = release(world, "growth")
    edit(world, "promotion", "4")
    steps["fail"] = {steps["waited"] + 1: {"promotion": "health Degraded"}, steps["waited"] + 2: {"promotion": "health Missing"}}
    with pytest.raises(SystemExit, match="NOT restored"):
        ship("dev", ["growth"], root=world)
    assert (release(world, "growth")["status"], "rolledBackAt" in release(world, "growth")) == ("pending", True)
    deploy.deploy("staging", ["growth"], root=world)
    assert release(world, "growth", "staging")["services"] == healthy["services"]


def test_a_promotion_uses_the_settings_of_the_promoted_release(world, steps, promoted):
    settings = world / "infra/gitops/envs/staging/services"
    both(world, "growth")
    first = release(world, "growth", "staging")
    (settings / "promotion.yaml").write_text("env: { A: b }\n")
    (settings / "audit.yaml").unlink()
    save(world)
    gitea.publish(world)
    deploy.deploy("staging", ["growth"], root=world)
    assert release(world, "growth", "staging") == first
    ship("dev", ["growth"], root=world)
    assert release(world, "growth", "staging") == first
    deploy.deploy("staging", ["growth"], root=world)
    later = release(world, "growth", "staging")["configRevision"]
    assert later != first["configRevision"]
    assert git(bare(world), "show", f"{later}:envs/staging/services/promotion.yaml") == "env: { A: b }"
    ship("dev", ["audit"], root=world)
    refused(world, "audit has no settings in envs/staging/services; this was read at .*, the commit that runs in dev: .*deploy.py dev audit, then promote again", deploy.deploy, "staging", ["audit"])


def test_a_promotion_checks_the_settings_and_secrets_of_the_promoted_code(world, steps, promoted, monkeypatch):
    ship("dev", ["growth"], root=world)
    edit(world, "promotion", "2")
    read = []

    def missing(root, unit, env, service):
        read.append((env, service, (root / PATHS["promotion"] / "main.go").read_text()))
        return ["KEY"] if service == "referral" else []

    monkeypatch.setattr(required_settings, "missing", missing)
    ran = release(world, "growth")["commit"][:12]
    said = refused(world, "missing in staging: referral needs KEY", deploy.deploy, "staging", ["growth"])
    assert f"; this was read at {ran}, the commit that runs in dev: after the change is on main run deploy.py dev growth, then promote again" in said
    assert read == [("staging", "promotion", "1"), ("staging", "referral", "1")]
    assert promoted["secrets"] == ["dev"]
    monkeypatch.setattr(required_settings, "missing", lambda root, unit, env, service: [])
    seen = []
    monkeypatch.setattr(deploy, "add_secrets", lambda root, env: seen.append((env, (root / PATHS["promotion"] / "main.go").read_text())))
    deploy.deploy("staging", ["growth"], root=world)
    assert seen == [("staging", "1")]


def test_a_promotion_needs_the_commit_in_the_checkout(world, steps, promoted):
    ship("dev", ["growth"], root=world)
    doc = {**release(world, "growth"), "commit": "1" * 40}
    gitea.write("foreign", lambda tree: (tree / "envs/dev/releases/growth.yaml").write_text(yaml.safe_dump(doc)))
    refused(world, "commit 111111111111 is not in this checkout", deploy.deploy, "staging", ["growth"])


def test_a_promoted_web_app_gets_the_image_of_its_environment(world, steps, promoted, monkeypatch):
    monkeypatch.setitem(PATHS, "admin", "apps/admin")
    web_app(world)
    shutil.copy(world / ADMIN, world / ADMIN.replace("/dev/", "/staging/"))
    first = save(world)
    ship("dev", ["admin"], root=world)
    edit(world, "admin", "2")
    green(world, "admin")
    deploy.deploy("staging", ["admin"], root=world)
    assert tags(world, "admin") == {"admin": f"sha-admin-1-dev-{first[:4]}"}
    assert tags(world, "admin", env="staging") == {"admin": f"sha-admin-1-staging-{first[:4]}"}


def test_a_promotion_takes_no_image_of_a_newer_build(world, steps, promoted):
    ship("dev", ["audit"], root=world)
    save_docs(world)
    newer = build_of(world, "audit")
    newer["commit"] = git(world, "rev-parse", "HEAD")
    newer["services"][0]["images"]["staging"] = {"tag": "sha-new-address", "migrateTag": "sha-new-address"}
    gitea.write("newer", lambda tree: (tree / "audit.yaml").write_text(yaml.safe_dump(newer)), "builds")
    deploy.deploy("staging", ["audit"], root=world)
    assert tags(world, "audit", env="staging") == {"audit": "sha-audit-1"}


def test_a_promotion_after_a_rollback_finds_the_newest_migrations(world, steps, promoted):
    ship("dev", ["growth"], root=world)
    edit(world, "promotion", "2")
    ship("dev", ["growth"], root=world)
    deploy.rollback("dev", ["growth"], root=world)
    deploy.deploy("staging", ["growth"], root=world)
    assert release(world, "growth", "staging")["services"] == release(world, "growth")["services"]
    assert tags(world, "growth", "migrateTag", "staging")["promotion"] == "sha-promotion-2"


def test_a_release_from_before_the_builds_is_not_promoted(world, steps, promoted):
    ship("dev", ["audit"], root=world)
    old = {**release(world, "audit"), "services": [{"name": "audit", "tag": "sha-old", "migrateTag": "sha-old"}]}
    gitea.write("old", lambda tree: (tree / "envs/dev/releases/audit.yaml").write_text(yaml.safe_dump(old)))
    refused(world, "no image of audit for staging.*deploy.py dev audit", deploy.deploy, "staging", ["audit"])


def test_the_stores_of_staging_are_released_from_main_and_alone(world, steps, promoted):
    ship("dev", ["audit"], root=world)
    head = save_docs(world)
    refused(world, "deploy.py staging platform", deploy.deploy, "staging", ["platform", "audit"])
    deploy.deploy("staging", ["platform"], root=world)
    doc = release(world, "platform", "staging")
    assert (doc["commit"], doc["status"], doc["stores"]) == (head, "healthy", "{pg.yaml}")


def test_a_failed_promotion_restores_the_group(world, steps, promoted):
    both(world, "audit", "growth")
    good = {n: release(world, n, "staging") for n in ("audit", "growth")}
    edit(world, "audit", "2")
    edit(world, "promotion", "2")
    ship("dev", ["audit", "growth"], root=world)
    dev = {n: release(world, n) for n in good}
    steps["fail"] = {steps["waited"] + 1: {"promotion": "health Degraded"}}
    with pytest.raises(SystemExit, match="staging-promotion: health Degraded.*audit, growth restored"):
        deploy.deploy("staging", ["audit", "growth"], root=world)
    assert git(bare(world), "log", "-3", "--format=%s").split("\n") == [
        "staging: audit growth restored", "staging: restore audit growth", "staging: promote audit growth"]
    for name, doc in good.items():
        now = release(world, name, "staging")
        assert (now["commit"], now["status"], tags(world, name, env="staging")) == (doc["commit"], "healthy", {s["name"]: s["tag"] for s in doc["services"]})
    assert {n: release(world, n) for n in good} == dev


def test_a_promotion_is_healthy_after_its_e2e(world, steps, promoted):
    both(world, "audit", "growth")
    assert steps["e2e"][1:] == [("staging", ["audit", "growth"], ["audit", "promotion", "referral"], "staging: promote audit growth")]
    edit(world, "promotion", "2")
    ship("dev", ["growth"], root=world)
    steps["e2e"].clear()
    deploy.deploy("staging", ["growth"], root=world)
    assert steps["e2e"] == [("staging", ["growth"], ["audit", "promotion", "referral"], "staging: promote growth")]
    assert release(world, "growth", "staging")["status"] == "healthy"
    deploy.rollback("staging", ["growth"], root=world)
    deploy.deploy("staging", ["platform"], root=world)
    assert len(steps["e2e"]) == 1


def test_a_red_e2e_brings_the_last_healthy_release_back(world, steps, promoted):
    both(world, "audit", "growth")
    good = {n: release(world, n, "staging") for n in ("audit", "growth")}
    edit(world, "audit", "2")
    edit(world, "promotion", "2")
    ship("dev", ["audit", "growth"], root=world)
    steps["e2e"].clear()
    steps["red"] = ["test_a, test_b"]
    with pytest.raises(SystemExit, match="the e2e in staging is red: test_a, test_b; audit, growth restored"):
        deploy.deploy("staging", ["audit", "growth"], root=world)
    for name, doc in good.items():
        now = release(world, name, "staging")
        assert (now["commit"], now["status"], [s["tag"] for s in now["services"]]) == (doc["commit"], "healthy", [s["tag"] for s in doc["services"]])
    assert tags(world, "growth", "migrateTag", env="staging")["promotion"] == "sha-promotion-2"
    assert len(steps["e2e"]) == 1


@pytest.mark.parametrize("error", [FileNotFoundError("ca.crt"), SystemExit("kubectl failed")])
def test_an_e2e_that_could_not_run_is_red(world, steps, promoted, monkeypatch, error):
    both(world, "growth")
    edit(world, "promotion", "2")
    ship("dev", ["growth"], root=world)

    def check(*args):
        raise error

    monkeypatch.setattr(release_e2e, "check", check)
    with pytest.raises(SystemExit, match="it could not run: .*growth restored"):
        deploy.deploy("staging", ["growth"], root=world)
    assert tags(world, "growth", env="staging")["promotion"] == "sha-promotion-1"
    assert release(world, "growth", "staging")["status"] == "healthy"


@pytest.mark.parametrize("red", ["", "test_a"])
def test_a_release_that_changed_during_the_e2e_is_left_alone(world, steps, promoted, monkeypatch, red):
    for version in ("1", "2"):
        edit(world, "promotion", version + "x")
        both(world, "growth")
    edit(world, "promotion", "3x")
    ship("dev", ["growth"], root=world)

    def check(*args):
        deploy.rollback("staging", ["growth"], root=world)
        return red

    monkeypatch.setattr(release_e2e, "check", check)
    with pytest.raises(SystemExit, match="growth in staging was changed by somebody else"):
        deploy.deploy("staging", ["growth"], root=world)
    assert tags(world, "growth", env="staging")["promotion"] == "sha-promotion-2x"
    assert release(world, "growth", "staging")["status"] == "healthy"


def test_a_red_e2e_of_an_unchanged_release_is_not_healthy(world, steps, promoted):
    both(world, "audit")
    steps["red"] = ["test_a"]
    with pytest.raises(SystemExit, match="test_a; audit did not change.*stays pending"):
        deploy.deploy("staging", ["audit"], root=world)
    assert release(world, "audit", "staging")["status"] == "pending"
    deploy.deploy("staging", ["audit"], root=world)
    assert release(world, "audit", "staging")["status"] == "healthy"


def test_a_red_e2e_of_a_first_release_removes_it(world, steps, promoted):
    ship("dev", ["audit", "growth"], root=world)
    steps["red"] = ["test_a"]
    with pytest.raises(SystemExit, match="test_a; audit removed, because it was never healthy in staging"):
        deploy.deploy("staging", ["audit"], root=world)
    assert git(bare(world), "ls-tree", "--name-only", "main:envs/staging/releases") == "platform.yaml"
    deploy.deploy("staging", ["growth"], root=world)
    assert release(world, "growth", "staging")["status"] == "healthy"


def test_a_group_that_was_cut_off_stays_together(world, steps, promoted, monkeypatch):
    both(world, "audit", "growth", "edge")
    contract(world, "referral", "2")
    edit(world, "gateway", "2")
    ship("dev", ["growth", "edge"], root=world)

    def cut(env, docs, timeout, on=True):
        raise KeyboardInterrupt

    with monkeypatch.context() as patch:
        patch.setattr(deploy, "wait", cut)
        with pytest.raises(KeyboardInterrupt):
            deploy.deploy("staging", ["growth", "edge"], root=world)
    refused(world, "edge is pending in staging.*deploy.py staging growth edge$", deploy.deploy, "staging", ["growth"])
    refused(world, "growth is pending in staging.*deploy.py staging edge growth --rollback$", deploy.rollback, "staging", ["edge"])
    refused(world, "edge, growth is pending in staging.*deploy.py staging audit edge growth$", deploy.deploy, "staging", ["audit"])
    steps["fail"] = {steps["waited"] + 1: {"referral": "health Degraded"}}
    with pytest.raises(SystemExit, match="growth, edge restored"):
        deploy.deploy("staging", ["growth", "edge"], root=world)
    assert release(world, "growth", "staging")["commit"] == release(world, "edge", "staging")["commit"] == release(world, "audit", "staging")["commit"]


def test_a_promotion_switches_staging_on(world, steps, promoted):
    (world / "infra/gitops/envs/staging/state.yaml").write_text("running: false\n")
    save(world)
    ship("dev", ["audit"], root=world)
    steps["waits"].clear()
    deploy.deploy("staging", ["audit"], root=world)
    assert steps["waits"] == [("staging: on", ["platform"], True), ("staging: promote audit", ["audit"], True)]
    assert state(world, "staging") == {"running": True}


def test_a_promotion_of_a_caller_before_its_provider_is_refused(world, steps, promoted):
    both(world, "audit", "growth", "edge")
    contract(world, "referral", "2")
    contract(world, "audit", "2")
    edit(world, "gateway", "2")
    ship("dev", ["audit", "growth", "edge"], root=world)
    promoted["secrets"].clear()
    said = refused(world, "gateway calls referral.*add growth", deploy.deploy, "staging", ["edge"])
    assert "gateway calls audit" in said and "deploy.py staging edge audit growth" in said
    assert promoted["secrets"] == []
    before = commits(world)
    deploy.deploy("staging", ["edge", "audit", "growth"], root=world)
    assert commits(world) == before + 2
    assert len(git(bare(world), "show", "--name-only", "--format=", "main~1").split()) == 3


def test_contexts_that_run_in_dev_with_other_contracts_need_one_commit(world, steps, promoted):
    ship("dev", ["growth"], root=world)
    contract(world, "referral", "2")
    ship("dev", ["edge"], root=world)
    refused(world, "move edge and growth at one commit.*deploy.py dev edge growth", deploy.deploy, "staging", ["edge", "growth"])


def test_a_rollback_names_the_contexts_that_must_go_back_too(world, steps, promoted):
    both(world, "growth", "edge")
    contract(world, "referral", "2")
    edit(world, "gateway", "2")
    edit(world, "referral", "2")
    both(world, "growth", "edge")
    refused(world, "gateway calls referral.*add growth.*deploy.py staging edge growth --rollback", deploy.rollback, "staging", ["edge"])
    before = commits(world)
    deploy.rollback("staging", ["edge", "growth"], root=world)
    assert commits(world) == before + 2
    assert tags(world, "edge", env="staging") == {"gateway": "sha-gateway-1"}
    assert tags(world, "edge") == {"gateway": "sha-gateway-2"}
    deploy.rollback("dev", ["edge"], root=world)
    assert tags(world, "edge") == {"gateway": "sha-gateway-1"}


def test_dev_is_not_compared(world, steps, promoted, monkeypatch):
    ship("dev", ["growth", "edge"], root=world)
    contract(world, "referral", "2")
    monkeypatch.setattr(deploy.compat, "refusals", lambda *args: pytest.fail("dev must not be compared"))
    ship("dev", ["edge"], root=world)


DIRTY = "migration of audit failed: database audit_db is dirty at version 2.*the owner decides.*docs/runbooks/failed-migration.md"


@pytest.mark.parametrize("env", ["dev", "staging"])
def test_a_failed_migration_names_its_database_and_version(world, steps, promoted, monkeypatch, env):
    both(world, "audit")
    edit(world, "audit", "2")
    green(world, "audit")
    if env == "staging":
        ship("dev", ["audit"], root=world)
    states, subjects = [("1", False), ("2", True)], []

    def read(where, database):
        assert (where, database) == (env, "audit_db")
        subjects.append(subject(world))
        return states.pop(0)

    monkeypatch.setattr(deploy, "migration_state", read)
    steps["fail"] = {steps["waited"] + 1: {"audit": "sync Running: waiting for hook"}, steps["waited"] + 2: {"audit": "health Missing"}}
    with pytest.raises(SystemExit, match=f"{DIRTY}.*NOT restored"):
        deploy.deploy(env, ["audit"], root=world)
    assert subjects[-1] == f"{env}: {'release' if env == 'dev' else 'promote'} audit"
    assert tags(world, "audit", "migrateTag", env) == {"audit": "sha-audit-1"}


def test_a_first_release_with_a_failed_migration_names_it_too(world, steps, monkeypatch):
    states = [("", False), ("2", True)]
    monkeypatch.setattr(deploy, "migration_state", lambda env, database: states.pop(0))
    steps["fail"] = {1: {"audit": "OutOfSync: one or more synchronization tasks failed"}}
    with pytest.raises(SystemExit, match=f"{DIRTY}.*no healthy release to restore"):
        ship("dev", ["audit"], root=world)


def test_an_unknown_database_after_a_failed_release_is_named(world, steps, monkeypatch):
    states = [("1", False), ("", None)]
    monkeypatch.setattr(deploy, "migration_state", lambda env, database: states.pop(0))
    steps["fail"] = {1: {"audit": "health Missing"}}
    with pytest.raises(SystemExit, match="dev-audit: health Missing; the version of audit_db is not known") as stopped:
        ship("dev", ["audit"], root=world)
    assert "dirty" not in str(stopped.value)


@pytest.mark.parametrize("act", ["release", "rollback", "promotion"])
def test_a_dirty_database_stops_a_release_before_its_tests(world, steps, promoted, monkeypatch, act):
    both(world, "audit", "growth")
    edit(world, "audit", "2")
    edit(world, "promotion", "2")
    both(world, "audit", "growth")
    edit(world, "audit", "3")
    env = "staging" if act == "promotion" else "dev"
    runs, built = list(steps["runs"]), list(steps["built"])
    promoted["secrets"].clear()
    monkeypatch.setattr(deploy, "migrating", lambda env, service: False)
    monkeypatch.setattr(deploy, "migration_state", lambda env, database: ("2", database == "audit_db"))
    run = deploy.rollback if act == "rollback" else deploy.deploy
    refused(world, DIRTY, run, env, ["growth", "audit"])
    monkeypatch.setattr(deploy, "migrating", lambda env, service: True)
    assert "owner decides" not in refused(world, "migration of audit to version 2 still runs", run, env, ["audit"])
    monkeypatch.setattr(deploy, "migration_state", lambda env, database: ("", None))
    refused(world, "audit_db.*not known", run, env, ["audit"])
    assert (steps["runs"], steps["built"], promoted["secrets"]) == (runs, built, [])


@pytest.mark.parametrize("act", ["release", "rollback", "promotion"])
def test_a_dirty_database_of_an_environment_that_was_off_stops_the_release(world, steps, promoted, monkeypatch, act):
    env = "staging" if act == "promotion" else "dev"
    both(world, "audit")
    edit(world, "audit", "2")
    ship("dev", ["audit"], root=world)
    good = release(world, "audit", env)
    turn("false", env)
    asked = []
    monkeypatch.setattr(deploy, "migrating", lambda env, service: False)
    monkeypatch.setattr(deploy, "migration_state", lambda env, database: asked.append(state(world, env)) or ("2", True))
    with pytest.raises(SystemExit, match=DIRTY):
        (deploy.rollback if act == "rollback" else deploy.deploy)(env, ["audit"], root=world)
    assert asked and all(seen == {"running": True} for seen in asked)
    assert release(world, "audit", env) == good


def test_the_first_release_of_the_stores_has_no_known_database(world, steps, monkeypatch):
    monkeypatch.setattr(deploy, "migration_state", lambda env, database: ("", None))
    ship("dev", ["platform", "audit"], root=world)
    assert release(world, "audit")["status"] == "healthy"


@pytest.mark.parametrize("code,out,wanted", [
    (0, "2|t\n", ("2", True)), (0, "2|f\n", ("2", False)), (0, "", ("", False)), (0, "odd", ("", None)), (1, "2|f", ("", None))])
def test_the_state_of_a_migration_is_only_read(monkeypatch, code, out, wanted):
    seen = []
    monkeypatch.setattr(ae, "kube", lambda *args, **kw: seen.append(args) or subprocess.CompletedProcess(args, code, out, "password"))
    assert REAL_STATE("staging", "audit_db") == wanted
    (args,) = seen
    assert args[:4] == ("-n", "agora-staging", "exec", "deploy/postgres")
    assert args[args.index("-d") + 1] == "audit_db" and args[-1] == "SELECT version, dirty FROM public.schema_migrations"


def test_a_running_migration_is_not_cut_off(cluster, monkeypatch):
    sources = application()["spec"]["sources"]
    own = {"phase": "Running", "operation": {"sync": {"sources": sources}}}
    cluster["apps"] = [application(status__operationState=own, status__sync__status="OutOfSync")]
    asked = []

    def migrating(env, name):
        asked.append((env, name))
        if len(asked) == 3:
            cluster["apps"] = [application()]
        return True

    clock = [0]
    monkeypatch.setattr(deploy, "migrating", migrating)
    monkeypatch.setattr(deploy.time, "time", lambda: clock[0])
    monkeypatch.setattr(deploy.time, "sleep", lambda seconds: clock.__setitem__(0, clock[0] + seconds))
    assert deploy.wait("dev", AUDIT, 2) == {}
    assert asked == [("dev", "audit")] * 3 and cluster["patches"] == []
    cluster["apps"] = [application(status__operationState=own, status__sync__status="OutOfSync")]
    monkeypatch.setattr(deploy, "MIGRATION_SECONDS", 10)
    assert "audit" in deploy.wait("dev", AUDIT, 2)
    assert len(cluster["patches"]) == 1


@pytest.mark.parametrize("active,log,wanted", [
    (1, "", True),
    (1, "[pod/a/migrate] stopped before the end", True),
    (1, "[pod/a/migrate] relation x does not exist\n[pod/b/migrate] migrate up: Dirty database version 2. Fix and force version.", False),
    (0, "", False)])
def test_a_migration_that_is_refused_again_does_not_run(monkeypatch, active, log, wanted):
    def kube(*args, **kw):
        out = json.dumps({"status": {"active": active}}) if "get" in args else log
        return subprocess.CompletedProcess(args, 0, out, "")

    monkeypatch.setattr(ae, "kube", kube)
    assert deploy.migrating("dev", "audit") is wanted


def test_a_migration_may_run_as_long_as_its_job():
    values = yaml.safe_load((ROOT / "infra/gitops/chart/values.yaml").read_text())
    assert deploy.MIGRATION_SECONDS >= values["migrate"]["activeDeadlineSeconds"]


@pytest.mark.parametrize("args,wanted", [
    (["staging", "edge", "--further", "growth, audit  edge"], ["edge", "growth", "audit"]),
    (["staging", "edge", "--further", ""], ["edge"]),
    (["staging", "edge", "--further=--rollback"], None),
    (["staging", "edge", "--further", "$(id);growth"], None),
    (["staging", "edge", "--further", "../growth"], None),
])
@pytest.mark.parametrize("how", ["deploy", "rollback"])
def test_further_contexts_are_checked_names(monkeypatch, args, wanted, how):
    seen = []
    monkeypatch.setattr(deploy, "running", lambda: True)
    monkeypatch.setattr(deploy, how, lambda env, names, timeout: seen.append((env, names)))
    args = [*args, *(["--rollback"] if how == "rollback" else [])]
    if wanted:
        deploy.main(args)
        assert seen == [("staging", wanted)]
    else:
        with pytest.raises(SystemExit, match="unknown context"):
            deploy.main(args)
        assert seen == []
