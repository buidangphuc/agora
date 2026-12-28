from __future__ import annotations

import re
import shlex
import shutil
import subprocess
import time
import urllib.request
import uuid
from collections.abc import Callable, Iterator
from pathlib import Path

import pytest
import yaml
from mlflow import MlflowClient

from modelregistry import seed, submit

pytestmark = pytest.mark.skipif(shutil.which("docker") is None, reason="needs Docker")

ROOT = Path(__file__).resolve().parents[5]
BUCKET = "local/mlflow-artifacts"


def docker(*args: str) -> str:
    done = subprocess.run(["docker", *args], capture_output=True, text=True, timeout=180, check=False)
    assert done.returncode == 0, f"docker {args[0]}: {done.stderr}"
    return done.stdout.strip()


def wait_until(what: str, ready: Callable[[], bool], seconds: float = 120) -> None:
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        if ready():
            return
        time.sleep(0.25)
    pytest.fail(f"{what} is not ready after {seconds:g} s")


def answers(url: str) -> bool:
    try:
        with urllib.request.urlopen(url, timeout=2) as response:
            return response.status == 200
    except OSError:
        return False


class Stack:
    def __init__(self) -> None:
        self.services = yaml.safe_load((ROOT / "infra/compose/infra.yaml").read_text())["services"]
        self.network = f"modelregistry-{uuid.uuid4().hex[:12]}"
        self.containers: list[str] = []
        self.url = ""
        self.minio = ""

    def run(self, name: str, *options: str) -> str:
        service = self.services[name]
        env = service.get("environment") or {}
        entrypoint = service.get("entrypoint") or []
        command = service.get("command") or []
        entrypoint, command = (shlex.split(v) if isinstance(v, str) else list(v) for v in (entrypoint, command))
        args = ["run", "-d", "--network", self.network, "--network-alias", name, *options]
        for key, value in env.items():
            args += ["-e", f"{key}={value}"]
        if "user" in service:
            args += ["--user", service["user"]]
        if entrypoint:
            args += ["--entrypoint", entrypoint[0]]
        container = docker(*args, service["image"], *entrypoint[1:], *command)
        self.containers.append(container)
        return container

    def start(self) -> None:
        docker("network", "create", self.network)
        postgres = self.run("postgres-mlflow")
        self.minio = self.run(
            "minio", "-p", "127.0.0.1::9000",
            "-e", "MC_CONFIG_DIR=/tmp/.mc", "-e", "MC_HOST_local=http://minioadmin:minioadmin@localhost:9000",
        )
        minio_url = f"http://{docker('port', self.minio, '9000/tcp').splitlines()[0]}/minio/health/ready"
        wait_until("minio", lambda: answers(minio_url))
        assert docker("wait", self.run("minio-init")) == "0"
        wait_until("postgres-mlflow", lambda: "accepting" in subprocess.run(
            ["docker", "exec", postgres, "pg_isready", "-h", "127.0.0.1", "-U", "mlflow", "-d", "mlflow"],
            capture_output=True, text=True, timeout=30, check=False).stdout)
        mlflow = self.run("mlflow", "-p", "127.0.0.1::5050")
        self.url = f"http://{docker('port', mlflow, '5050/tcp').splitlines()[0]}"
        wait_until("mlflow", lambda: answers(f"{self.url}/health"))

    def stop(self) -> None:
        for container in self.containers:
            subprocess.run(["docker", "rm", "-f", "-v", container], capture_output=True, timeout=60, check=False)
        subprocess.run(["docker", "network", "rm", self.network], capture_output=True, timeout=60, check=False)

    def listing(self) -> list[str]:
        return sorted(docker("exec", self.minio, "mc", "ls", "--recursive", "--json", BUCKET).splitlines())

    def objects(self, run_id: str) -> list[str]:
        keys = re.findall(r'"key":"([^"]+)"', "".join(self.listing()))
        return [key for key in keys if f"/{run_id}/" in f"/{key}"]


@pytest.fixture(scope="module")
def stack() -> Iterator[Stack]:
    running = Stack()
    try:
        running.start()
        yield running
    finally:
        running.stop()


@pytest.fixture
def client(stack: Stack, tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> MlflowClient:
    monkeypatch.delenv("MLFLOW_REGISTRY_URI", raising=False)
    monkeypatch.setenv("MLFLOW_TRACKING_URI", stack.url)
    policies = tmp_path / "policies.yaml"
    policy = {"primary": "ndcg@10", "min_relative_improvement": 0.05}
    policies.write_text(yaml.safe_dump({"probe": policy, "gate-probe": policy, "kept-probe": policy}))
    monkeypatch.setenv("MODELREGISTRY_POLICIES", str(policies))
    return MlflowClient(tracking_uri=stack.url, registry_uri=stack.url)


def test_run_and_artifact_are_stored_in_minio(stack: Stack, client: MlflowClient, tmp_path: Path) -> None:
    model = tmp_path / "model.bin"
    model.write_text("weights-7")
    run_id = client.create_run("0").info.run_id

    decision = submit("probe", run_id, {"ndcg@10": 0.1}, model, {"eval_protocol": "p1"})

    assert decision.version == 1
    stored = client.get_model_version("probe", "1")
    assert (stored.run_id, stored.source) == (run_id, f"runs:/{run_id}/model")
    keys = stack.objects(run_id)
    assert [key.rsplit("/", 2)[-2:] for key in keys] == [["model", "model.bin"]]
    assert docker("exec", stack.minio, "mc", "cat", f"{BUCKET}/{keys[0]}") == "weights-7"


def test_submit_promotes_on_a_real_server(client: MlflowClient, tmp_path: Path) -> None:
    model = tmp_path / "model.bin"
    model.write_text("w")
    assert seed("gate-probe", {"ndcg@10": 0.10}, {"eval_protocol": "p1"}, "first", model).version == 1
    run_id = client.create_run("0").info.run_id

    decision = submit("gate-probe", run_id, {"ndcg@10": 0.20}, model, {"eval_protocol": "p1"})

    assert (decision.version, decision.outcome) == (2, "promoted")
    aliases = client.get_registered_model("gate-probe").aliases
    assert {name: int(version) for name, version in aliases.items()} == {"champion": 2, "previous": 1}
    assert client.get_model_version("gate-probe", "2").tags["gate.outcome"] == "promoted"
    assert client.get_run(run_id).data.metrics == {"ndcg_at_10": 0.2}

    weaker = client.create_run("0").info.run_id
    assert submit("gate-probe", weaker, {"ndcg@10": 0.205}, model, {"eval_protocol": "p1"}).outcome == "rejected"
    assert int(client.get_registered_model("gate-probe").aliases["champion"]) == 2


def test_a_second_init_run_keeps_the_stored_objects(stack: Stack, client: MlflowClient, tmp_path: Path) -> None:
    model = tmp_path / "model.bin"
    model.write_text("kept")
    run_id = client.create_run("0").info.run_id
    submit("kept-probe", run_id, {"ndcg@10": 0.1}, model, {"eval_protocol": "p1"})
    before = stack.listing()
    assert stack.objects(run_id)

    assert docker("wait", stack.run("minio-init")) == "0"

    assert stack.listing() == before
