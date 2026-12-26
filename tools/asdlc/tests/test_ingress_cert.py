import os
import shutil
import socket
import ssl
import stat
import subprocess
import threading
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
KUBECTL = """#!/usr/bin/env bash
echo "$*" >> "$HOME/calls"
case "$*" in
  *"-f -"*) cat > /dev/null ;;
  *"create secret tls"*) echo "kind: Secret" ;;
esac
"""


class Machine:
    def __init__(self, folder):
        self.home, self.repo = folder / "home", folder / "repo"
        self.tls = self.home / ".config/agora/tls"
        for part in ("infra/cluster", "infra/gitops/envs"):
            shutil.copytree(ROOT / part, self.repo / part)
        (folder / "bin").mkdir()
        self.home.mkdir()
        kubectl = folder / "bin/kubectl"
        kubectl.write_text(KUBECTL)
        kubectl.chmod(0o755)
        self.path = f"{kubectl.parent}:{os.environ['PATH']}"

    def run(self, **env):
        done = subprocess.run(["bash", str(self.repo / "infra/cluster/ingress-cert.sh")], capture_output=True, text=True,
                              env={**os.environ, "HOME": str(self.home), "PATH": self.path, **env})
        assert done.returncode == 0, done.stderr
        self.shown = done.stdout + done.stderr + (self.home / "calls").read_text()
        return self.files()

    def files(self):
        return {p.name: p.read_bytes() for p in self.tls.iterdir()}

    def add_environment(self, name):
        envs = self.repo / "infra/gitops/envs"
        shutil.copytree(envs / "dev", envs / name)

    def connect(self, host, trusted=True):
        served = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        served.load_cert_chain(self.tls / "tls.crt", self.tls / "tls.key")
        client = ssl.create_default_context(cafile=self.tls / "ca.crt" if trusted else None)
        ours, theirs = socket.socketpair()

        def answer():
            try:
                served.wrap_socket(theirs, server_side=True).close()
            except OSError:
                theirs.close()

        thread = threading.Thread(target=answer)
        thread.start()
        try:
            client.wrap_socket(ours, server_hostname=host).close()
        finally:
            ours.close()
            thread.join(10)


@pytest.fixture
def machine(tmp_path):
    return Machine(tmp_path)


def test_the_certificate_names_the_hosts_of_every_environment(machine):
    machine.run()
    for host in ("dev.localtest.me", "api.dev.localtest.me", "staging.localtest.me", "admin.staging.localtest.me"):
        machine.connect(host)
        with pytest.raises(ssl.SSLCertVerificationError):
            machine.connect(host, trusted=False)
    for host in ("api.other.localtest.me", "localtest.me", "example.com"):
        with pytest.raises(ssl.SSLCertVerificationError):
            machine.connect(host)


def test_a_second_run_keeps_the_certificate(machine):
    assert machine.run() == machine.run()


def test_a_new_environment_gets_a_certificate_of_the_same_authority(machine):
    first = machine.run()
    machine.add_environment("other")
    second = machine.run()
    machine.connect("api.other.localtest.me")
    machine.connect("api.dev.localtest.me")
    assert (first["ca.crt"], first["ca.key"]) == (second["ca.crt"], second["ca.key"])
    assert first["tls.crt"] != second["tls.crt"]


def test_a_certificate_that_ends_soon_is_replaced(machine):
    first = machine.run(LEAF_DAYS="10")
    second = machine.run()
    assert first["ca.crt"] == second["ca.crt"] and first["tls.crt"] != second["tls.crt"]
    assert machine.run() == second


def test_the_key_of_the_authority_stays_on_the_machine(machine):
    files = machine.run()
    for name in ("ca.key", "tls.key"):
        assert stat.S_IMODE((machine.tls / name).stat().st_mode) == 0o600
        assert files[name].decode().splitlines()[1] not in machine.shown
    assert "ca.key" not in machine.shown
    calls = (machine.home / "calls").read_text().splitlines()
    assert calls and all(c.startswith("--context kind-marketplace ") for c in calls)


def test_the_authority_can_sign_only_hosts_of_this_machine(machine):
    machine.run()
    shown = subprocess.run(["openssl", "x509", "-in", str(machine.tls / "ca.crt"), "-noout", "-ext", "nameConstraints"], capture_output=True, text=True).stdout
    assert "critical" in shown and "DNS:localtest.me" in shown
