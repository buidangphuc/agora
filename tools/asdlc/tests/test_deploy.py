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
    units = ae.unit_map(ROOT)
    monkeypatch.setattr(ae, "unit_map", lambda src=None: units)
    monkeypatch.setattr(gitea, "remote", lambda repo: str(tmp_path / f"{repo}.git"))
    monkeypatch.setattr(gitea, "SECRET", tmp_path / "password")
    monkeypatch.setattr(ae, "push_image", lambda ref, repo: f"sha-{ref.split(':')[0]}-1")
    monkeypatch.setattr(deploy, "refresh", lambda env: None)
    monkeypatch.setattr(deploy, "wait", lambda env, written, timeout: None)
    return root


def bare(root):
    return root.parent / "gitops.git"


def release(root, name):
    return yaml.safe_load(git(bare(root), "show", f"main:envs/dev/releases/{name}.yaml"))


def commits(root):
    return int(git(bare(root), "rev-list", "--count", "main"))


def test_a_release_names_the_services_and_the_settings_of_one_context(world):
    deploy.deploy("dev", ["growth"], root=world)
    doc = release(world, "growth")
    assert doc["context"] == "growth"
    assert doc["services"] == [{"name": "promotion", "tag": "sha-agora-promotion-1"}, {"name": "referral", "tag": "sha-agora-referral-1"}]
    assert git(bare(world), "ls-tree", "--name-only", "main:envs/dev/releases") == "growth.yaml"
    assert git(bare(world), "log", "-1", "--format=%s", doc["configRevision"]).startswith("gitops: publish")


def test_changed_settings_reach_only_the_context_that_is_released(world):
    deploy.deploy("dev", ["audit", "growth"], root=world)
    audit, growth = release(world, "audit"), release(world, "growth")
    (world / "infra/gitops/envs/dev/services/audit.yaml").write_text("env: { A: b }\n")
    gitea.publish(world)
    assert (release(world, "audit"), release(world, "growth")) == (audit, growth)
    deploy.deploy("dev", ["audit"], root=world)
    assert release(world, "audit")["configRevision"] != audit["configRevision"]
    assert release(world, "growth") == growth


def test_a_release_file_does_not_count_as_a_setting(world):
    deploy.deploy("dev", ["audit"], root=world)
    first = release(world, "audit")["configRevision"]
    deploy.deploy("dev", ["edge"], root=world)
    assert release(world, "edge")["configRevision"] == first


def test_contexts_released_together_are_one_commit(world):
    gitea.publish(world)
    before = commits(world)
    deploy.deploy("dev", ["platform", "audit", "growth"], root=world)
    assert commits(world) == before + 1
    assert release(world, "platform")["stores"] == "{pg.yaml}"


@pytest.mark.parametrize("env,name,message", [
    ("dev", "shop", "unknown context shop"),
    ("dev", "messaging", "messaging has no settings in envs/dev/services"),
    ("prod", "audit", "unknown environment prod"),
])
def test_an_unknown_target_changes_nothing(world, env, name, message):
    gitea.publish(world)
    before = commits(world)
    with pytest.raises(SystemExit, match=message):
        deploy.deploy(env, ["audit", name], root=world)
    assert commits(world) == before


def application(**over):
    source = {"repoURL": "r", "targetRevision": "rev2", "helm": {"parameters": [{"name": "images.agora-audit", "value": "sha-2"}]}}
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
    ({"spec__sources__1__helm": {"parameters": [{"name": "images.agora-audit", "value": "sha-1"}]}}, "new image"),
    ({"status__sync__comparedTo": {"sources": []}}, "Synced"),
    ({"status__sync__status": "OutOfSync"}, "OutOfSync"),
    ({"status__operationState": {"phase": "Failed", "message": "migrate failed", "operation": {"sync": {"sources": OWN}}}}, "migrate failed"),
    ({"status__operationState": {"phase": "Failed", "message": "terminated", "operation": {"sync": {"sources": []}}}}, ""),
    ({"status__health__status": "Degraded"}, "Degraded"),
])
def test_healthy_alone_is_not_enough(over, reason):
    found = deploy.problem(application(**over), "rev2", "sha-2")
    assert (reason in found) if reason else found == ""


OLD_SYNC = {"phase": "Running", "message": "waiting for hook", "operation": {"sync": {"sources": [{"targetRevision": "rev1"}]}}}
AUDIT = {"audit": {"configRevision": "rev2", "services": [{"name": "audit", "tag": "sha-2"}]}}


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
    deploy.wait("dev", AUDIT, 5)
    assert cluster["patches"] == [("dev-audit", {"status": {"operationState": {"phase": "Terminating"}}})]


def test_a_running_sync_of_this_release_is_left_alone(cluster):
    sources = application()["spec"]["sources"]
    own = {"phase": "Running", "operation": {"sync": {"sources": sources}}}
    cluster["apps"] = [application(status__operationState=own, status__sync__status="OutOfSync"), application()]
    deploy.wait("dev", AUDIT, 5)
    assert cluster["patches"] == []


def test_a_release_that_does_not_get_healthy_is_stopped_and_is_an_error(cluster):
    sources = application()["spec"]["sources"]
    own = {"phase": "Running", "message": "migrate failed", "operation": {"sync": {"sources": sources}}}
    cluster["apps"] = [application(status__operationState=own, status__sync__status="OutOfSync")]
    with pytest.raises(SystemExit, match="dev-audit: OutOfSync: migrate failed"):
        deploy.wait("dev", AUDIT, 0.05)
    assert cluster["patches"] == [("dev-audit", {"status": {"operationState": {"phase": "Terminating"}}})]
