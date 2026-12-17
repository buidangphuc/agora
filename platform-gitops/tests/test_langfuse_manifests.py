import os
import re
import shutil
import stat
import subprocess
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parent.parent
LANGFUSE_DIR = ROOT / "platform/langfuse"
APP = ROOT / "argocd/apps/langfuse.yaml"
SENSITIVE = re.compile(r"password|passwd|secret|access_?key|salt|encryption|api_?key|token", re.I)
CRED_URI = re.compile(r"://[^/\s:@]+:[^/\s@$]+@")
REF_KEYS = {"secretKeyRef", "configMapKeyRef", "fieldRef", "resourceFieldRef"}
POD_KINDS = {"Deployment", "StatefulSet", "Job", "CronJob", "Pod"}


def _kustomize_cmd():
    if shutil.which("kustomize"):
        return ["kustomize", "build"]
    if shutil.which("kubectl"):
        return ["kubectl", "kustomize"]
    return None


def _helm_command(tmp_path):
    helm = shutil.which("helm")
    if helm is None:
        return None
    probe = subprocess.run([helm, "version", "-c", "--short"], capture_output=True, text=True)
    if probe.returncode == 0:
        return helm
    shim = tmp_path / "helm-shim"
    shim.write_text(f'#!/bin/sh\nif [ "$1" = "version" ]; then echo v3.99.0; exit 0; fi\nexec "{helm}" "$@"\n')
    shim.chmod(shim.stat().st_mode | stat.S_IXUSR)
    return str(shim)


def render(tmp_path) -> list:
    cmd = _kustomize_cmd()
    if cmd is None:
        pytest.skip("neither kustomize nor kubectl is installed; cannot run `kustomize build --enable-helm`")
    helm = _helm_command(tmp_path)
    if helm is None:
        pytest.skip("helm is not installed; `kustomize build --enable-helm` needs it to inflate the langfuse chart")
    work = tmp_path / "langfuse"
    shutil.copytree(LANGFUSE_DIR, work, ignore=shutil.ignore_patterns("charts"))
    proc = subprocess.run(
        [*cmd, "--enable-helm", "--helm-command", helm, str(work)],
        capture_output=True, text=True, timeout=300, env={**os.environ},
    )
    assert proc.returncode == 0, proc.stderr
    return [d for d in yaml.safe_load_all(proc.stdout) if d]


@pytest.fixture(scope="module")
def rendered(tmp_path_factory):
    return render(tmp_path_factory.mktemp("langfuse-render"))


def of_kind(docs, kind):
    return [d for d in docs if d.get("kind") == kind]


def pod_specs(docs):
    for d in docs:
        if d.get("kind") not in POD_KINDS:
            continue
        spec = d["spec"]
        if d["kind"] == "CronJob":
            spec = spec["jobTemplate"]["spec"]
        if d["kind"] != "Pod":
            spec = spec["template"]["spec"]
        yield d, spec


def find_literal_credentials(docs):
    offenders = []
    for d in docs:
        name = f'{d["kind"]}/{d["metadata"]["name"]}'
        if d["kind"] == "Secret" and (d.get("data") or d.get("stringData")):
            offenders.append(f"{name}: literal Secret manifest")
        if d["kind"] == "ConfigMap":
            for k, v in (d.get("data") or {}).items():
                if SENSITIVE.search(k) and v:
                    offenders.append(f"{name}: data.{k}")
    for d, spec in pod_specs(docs):
        for c in [*spec.get("initContainers", []), *spec["containers"]]:
            for e in c.get("env", []):
                if "valueFrom" in e:
                    if not REF_KEYS & set(e["valueFrom"]):
                        offenders.append(f'{d["metadata"]["name"]}: env {e["name"]} unsupported valueFrom')
                    continue
                val = str(e.get("value", ""))
                if SENSITIVE.search(e["name"]) and val and not val.startswith("$("):
                    offenders.append(f'{d["metadata"]["name"]}: env {e["name"]} literal')
                if CRED_URI.search(val):
                    offenders.append(f'{d["metadata"]["name"]}: env {e["name"]} embeds credentials')
    return offenders


def test_no_ingress_clusterip_only(rendered):
    assert of_kind(rendered, "Ingress") == []
    assert of_kind(rendered, "HTTPRoute") == []
    services = of_kind(rendered, "Service")
    assert services
    for svc in services:
        assert svc["spec"].get("type", "ClusterIP") == "ClusterIP", svc["metadata"]["name"]
    web = [s for s in services if s["metadata"]["name"] == "langfuse-web"]
    assert len(web) == 1, "langfuse-web must be exposed by exactly one ClusterIP Service"


def test_credentials_from_vault_refs(rendered):
    assert of_kind(rendered, "ExternalSecret"), "credentials must come from an ExternalSecret (Vault)"
    assert find_literal_credentials(rendered) == []


def test_credential_scanner_rejects_literals():
    bad = [
        {"kind": "Secret", "metadata": {"name": "s"}, "data": {"password": "aHVudGVyMg=="}},
        {"kind": "ConfigMap", "metadata": {"name": "c"}, "data": {"SALT": "abc"}},
        {
            "kind": "Deployment",
            "metadata": {"name": "d"},
            "spec": {"template": {"spec": {"containers": [{"name": "x", "env": [
                {"name": "NEXTAUTH_SECRET", "value": "hunter2"},
                {"name": "DATABASE_URL", "value": "postgresql://u:pw@host:5432/db"},
            ]}]}}},
        },
    ]
    assert len(find_literal_credentials(bad)) == 4
    good = [
        {
            "kind": "Deployment",
            "metadata": {"name": "d"},
            "spec": {"template": {"spec": {"containers": [{"name": "x", "env": [
                {"name": "SALT", "valueFrom": {"secretKeyRef": {"name": "s", "key": "salt"}}},
            ]}]}}},
        },
    ]
    assert find_literal_credentials(good) == []


def test_argocd_app_source_path():
    assert APP.exists(), f"{APP} does not exist"
    app = yaml.safe_load(APP.read_text())
    assert app["kind"] == "Application"
    assert app["spec"]["source"]["path"] == "platform/langfuse"
    assert app["spec"]["destination"].get("namespace")
