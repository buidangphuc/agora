import os
import subprocess
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
CLUSTER = ROOT / "infra/cluster"
NODE = "marketplace-control-plane"
STARTED = "2026-12-25T10:00:05"
FAKES = {
    "kind": """
[ ! -f "$FAKE/no-docker" ] || { echo "failed to list clusters: Cannot connect to the Docker daemon" >&2; exit 1; }
case "$*" in
  "get clusters") [ ! -f "$FAKE/node" ] || echo marketplace ;;
  "create cluster"*) echo running > "$FAKE/node" ;;
  "delete cluster"*) rm "$FAKE/node" ;;
esac
""",
    "docker": f"""
case "$*" in
  "inspect"*StartedAt*) echo {STARTED}.123456789Z ;;
  "inspect"*{NODE}) [ "$(cat "$FAKE/node")" = running ] && echo true || echo false ;;
  "inspect"*) echo true ;;
  "stop"*{NODE}) echo stopped > "$FAKE/node" ;;
  "start"*{NODE}) echo running > "$FAKE/node" ;;
esac
""",
    "kubectl": """
[ "$(cat "$FAKE/node")" = running ] || { echo refused >&2; exit 1; }
case "$*" in
  *"-f -"*) cat >> "$FAKE/applied" ;;
  *"get node"*)
    line="$(head -n 1 "$FAKE/answers")"
    [ "$(wc -l < "$FAKE/answers")" -le 1 ] || { tail -n +2 "$FAKE/answers" > "$FAKE/rest"; mv "$FAKE/rest" "$FAKE/answers"; }
    [ "$line" != refused ] || exit 1
    printf '%s' "$line" ;;
esac
""",
    "curl": """
printf 'kind: Service\n---\nkind: Deployment\nspec: { template: { spec: { containers: [{ args: [/controller] }] } } }\n'
""",
    "sleep": "",
}


class Plane:
    def __init__(self, folder):
        self.folder, self.log = folder, folder / "calls"
        for name, body in FAKES.items():
            file = folder / "bin" / name
            file.parent.mkdir(exist_ok=True)
            file.write_text(f'#!/usr/bin/env bash\necho "{name} $*" >> "$FAKE/calls"\n{body}')
            file.chmod(0o755)
        self.answers(f"True {STARTED[:-2]}09Z")

    def answers(self, *lines):
        (self.folder / "answers").write_text("".join(f"{line}\n" for line in lines))

    def node(self, state=None):
        file = self.folder / "node"
        if state:
            file.write_text(f"{state}\n")
        return file.read_text().strip() if file.exists() else None

    def run(self, *command):
        self.log.write_text("")
        env = {**os.environ, "FAKE": str(self.folder), "HOME": str(self.folder), "PATH": f"{self.folder / 'bin'}:{os.environ['PATH']}"}
        env.pop("CONFIRM", None)
        done = subprocess.run(command, capture_output=True, text=True, env=env, timeout=60)
        self.calls = self.log.read_text().splitlines()
        return done

    def make(self, *args):
        return self.run("make", "-s", "-C", str(CLUSTER), *args)

    def start(self):
        return self.run("bash", str(CLUSTER / "kind/bootstrap.sh"))

    def changes(self):
        return [c for c in self.calls if c.startswith(("docker ", "kind ")) and not c.startswith(("docker inspect", "kind get"))]


@pytest.fixture
def plane(tmp_path):
    return Plane(tmp_path)


def test_stopping_the_cluster_keeps_its_node(plane):
    plane.node("running")
    for _ in range(2):
        done = plane.make("cluster-down")
        assert done.returncode == 0 and "docker system prune" in done.stdout
        assert plane.node() == "stopped"
        assert plane.changes() == [f"docker stop -t 60 {NODE}"]


def test_stopping_without_a_cluster_is_no_error(plane):
    done = plane.make("cluster-down")
    assert (done.returncode, plane.changes()) == (0, [])
    assert "no cluster" in done.stdout


@pytest.mark.parametrize("act", ["cluster-down", "bootstrap"])
def test_an_unknown_list_of_clusters_is_an_error(plane, act):
    plane.node("running")
    (plane.folder / "no-docker").touch()
    done = plane.start() if act == "bootstrap" else plane.make(act)
    assert done.returncode != 0 and "Cannot connect" in done.stderr
    assert "no cluster" not in done.stdout and plane.changes() == []


def test_a_stopped_cluster_is_started_again(plane):
    plane.node("stopped")
    done = plane.start()
    assert done.returncode == 0, done.stderr
    assert plane.node() == "running"
    assert plane.changes() == [f"docker start {NODE}", "docker network connect kind kind-registry"]
    plane.start()
    assert plane.changes() == ["docker network connect kind kind-registry"]


def test_a_new_cluster_is_created_once(plane):
    assert plane.start().returncode == 0
    assert [c.split(" --config")[0] for c in plane.changes()] == ["kind create cluster --name marketplace", "docker network connect kind kind-registry"]


def test_a_started_node_is_waited_for(plane):
    plane.node("stopped")
    plane.answers("refused", "True 2026-12-25T09:00:00Z", "Unknown 2026-12-25T10:00:06Z", "False 2026-12-25T10:00:07Z", "True 2026-12-25T10:00:09Z")
    assert plane.start().returncode == 0
    asked = [i for i, c in enumerate(plane.calls) if " get node " in c]
    applied = [i for i, c in enumerate(plane.calls) if " apply " in c]
    assert len(asked) == 5 and asked[-1] < applied[0]
    plane.answers("True 2026-12-25T09:00:00Z")
    done = plane.start()
    assert done.returncode != 0 and f"docker logs {NODE}" in done.stderr
    assert not [c for c in plane.calls if " apply " in c]


def test_the_start_uses_only_the_local_cluster(plane):
    plane.node("running")
    assert plane.start().returncode == 0
    used = [c for c in plane.calls if c.startswith("kubectl ")]
    assert used and all(c.startswith("kubectl --context kind-marketplace ") for c in used)


@pytest.mark.parametrize("args", [[], ["CONFIRM="], ["CONFIRM=yes"]])
def test_deleting_the_cluster_needs_its_name(plane, args):
    plane.node("stopped")
    done = plane.make("cluster-delete", *args)
    assert done.returncode != 0 and plane.changes() == [] and plane.node() == "stopped"
    for word in ("CONFIRM=marketplace", "databases", "Secrets", "cluster-down"):
        assert word in done.stderr


def test_deleting_the_cluster_keeps_gitea_and_the_registry(plane):
    plane.node("stopped")
    assert plane.make("cluster-delete", "CONFIRM=marketplace").returncode == 0
    assert plane.changes() == ["kind delete cluster --name marketplace"]


def test_the_ingress_serves_the_certificate_of_this_machine(plane):
    plane.node("running")
    done = plane.start()
    assert done.returncode == 0, done.stderr
    docs = [d for d in yaml.safe_load_all((plane.folder / "applied").read_text()) if d]
    controller = next(d for d in docs if d["kind"] == "Deployment")
    assert controller["spec"]["template"]["spec"]["containers"][0]["args"] == ["/controller", "--default-ssl-certificate=ingress-nginx/default-certificate"]
    created = next(i for i, c in enumerate(plane.calls) if "create secret tls default-certificate" in c)
    assert created < next(i for i, c in enumerate(plane.calls) if c.startswith("curl ") and "ingress-nginx" in c)
