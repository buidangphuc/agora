"""The e2e of a release to dev and of a promotion (plans/context-deploy/full-cluster-e2e.md): the scenarios of the released services, over the public hosts, once more for the red ones."""
import base64
import contextlib
import json
import os
import signal
import subprocess
import tarfile
import tempfile
import time
from pathlib import Path

import yaml

import agora_env as ae
import gitea
from envlib import e2e

TOOLS = Path(__file__).resolve().parent
VENV = Path.home() / ".local/share/agora-ci/e2e-venv"
GROUP = VENV.with_suffix(".group")
AUTHORITY = Path.home() / ".config/agora/tls/ca.crt"
LIMIT_SECONDS = 1200
READY_SECONDS = 180
WORKERS = 4
NO_TESTS = 5
POLL_SECONDS = 5
TERM_SECONDS = 10
STAGES = {"parallel": ("not destructive", WORKERS), "serial": ("destructive", 0)}
HOSTS = {"BASE_URL": "buyer", "SELLER_BASE_URL": "seller", "ADMIN_BASE_URL": "admin", "SHIPPING_BASE_URL": "shipping", "GATEWAY_URL": "gateway"}


class Stopped(Exception):
    """The caller ended the run before it had a result."""


class CouldNotRun(str):
    """Why an e2e is red without a result of its scenarios."""


def settings(root, env):
    found = {"AGORA_ENV": env, "HEADLESS": "true", "SSL_CERT_FILE": str(AUTHORITY), "RECOMMENDATIONS_TRAINED": "false"}
    services = {f.stem: yaml.safe_load(f.read_text()) or {} for f in (root / "infra/gitops/envs" / env / "services").glob("*.yaml")}
    for name, service in HOSTS.items():
        if host := services.get(service, {}).get("ingress", {}).get("host"):
            found[name] = f"https://{host}"
    for service, names in e2e.WINDOWS.items():
        given = services.get(service, {}).get("env") or {}
        found.update({name: str(given[name]) for name in names if name in given})
    return found


def admin_password(env):
    shown = ae.kube("-n", f"agora-{env}", "get", "secret", "identity-env", "-o", "jsonpath={.data.SEED_ADMIN_PASSWORD}").stdout
    return base64.b64decode(shown).decode()


def end_group(group, how):
    with contextlib.suppress(ProcessLookupError, PermissionError):
        os.killpg(group, how)


def end_leftover():
    if not GROUP.exists():
        return
    group = GROUP.read_text().strip()
    if str(VENV) in subprocess.run(["ps", "-o", "command=", "-g", group], capture_output=True, text=True).stdout:
        end_group(int(group), signal.SIGKILL)
    GROUP.unlink()


def stop(process):
    for how in (signal.SIGTERM, signal.SIGKILL):
        end_group(process.pid, how)
        with contextlib.suppress(subprocess.TimeoutExpired):
            process.wait(timeout=TERM_SECONDS)


def run(cmd, cwd, env, end, stop_if=None):
    process = subprocess.Popen(cmd, cwd=cwd, env=env, start_new_session=True)
    GROUP.parent.mkdir(parents=True, exist_ok=True)
    GROUP.write_text(str(process.pid))
    try:
        while True:
            left = max(end - time.monotonic(), 1)
            with contextlib.suppress(subprocess.TimeoutExpired):
                return process.wait(timeout=min(left, POLL_SECONDS) if stop_if else left)
            if time.monotonic() >= end:
                return None
            if stop_if and stop_if():
                raise Stopped
    finally:
        stop(process)
        GROUP.unlink(missing_ok=True)


def is_ready(url, seconds=READY_SECONDS):
    end, quick = time.monotonic() + seconds, 0
    while quick < 3 and time.monotonic() < end:
        took = e2e.login_seconds(url, str(AUTHORITY))
        quick = quick + 1 if took is not None and took < e2e.QUICK_ANSWER else 0
        time.sleep(0.5)
    return quick == 3


def red_ones(cache):
    file = cache / "v/cache/lastfailed"
    names = sorted(json.loads(file.read_text())) if file.exists() else []
    return ", ".join(name.partition("::")[2] or name for name in names[:5]) + (f" and {len(names) - 5} more" if len(names) > 5 else "")


def newest(root, commits):
    order = gitea.run(["git", "rev-list", "--topo-order", "--no-walk=sorted", *commits], cwd=root).stdout.split()
    return next((c for c in order if all(gitea.run(["git", "merge-base", "--is-ancestor", other, c], check=False, cwd=root).returncode == 0 for other in commits)), order[0])


def unpack(root, commit, folder):
    packed = folder / "tree.tar"
    gitea.run(["git", "archive", "-o", packed, commit], cwd=root)
    with tarfile.open(packed) as archive:
        archive.extractall(folder / "tree", filter="data")
    return folder / "tree"


def check(root, env, docs, running, stop_if=None):
    """Why the release is red, or an empty text."""
    services = sorted(s["name"] for doc in docs.values() for s in doc.get("services", []))
    end = time.monotonic() + LIMIT_SECONDS
    end_leftover()
    with tempfile.TemporaryDirectory() as folder:
        tree = unpack(root, newest(root, list(dict.fromkeys(doc["commit"] for doc in docs.values()))), Path(folder))
        given = settings(tree, env)
        if not is_ready(given["GATEWAY_URL"]):
            return CouldNotRun(f"{given['GATEWAY_URL']} does not answer quickly")
        base = {**os.environ, "UV_PROJECT_ENVIRONMENT": str(VENV), "PLAYWRIGHT_SKIP_BROWSER_GC": "1"}
        if run(["uv", "sync", "--frozen", "--all-extras", "--quiet"], tree / "e2e", base, end) != 0:
            return CouldNotRun("the Python environment of the e2e could not be made")
        if run([str(VENV / "bin/python"), "-m", "playwright", "install", "chromium"], tree / "e2e", base, end) != 0:
            return CouldNotRun("the browser of the e2e could not be installed")
        base |= {**given, "SEED_ADMIN_PASSWORD": admin_password(env), "PYTHONPATH": str(TOOLS)}
        ran = False
        for stage, (marker, workers) in STAGES.items():
            cut = stop_if if workers else None
            if stop_if and not workers and stop_if():
                raise Stopped
            cache = Path(folder) / f"cache-{stage}"
            cmd = [str(VENV / "bin/python"), "-m", "pytest", "-q", "--tb=short", "-m", marker, "-o", f"cache_dir={cache}", "-p", "release_scenarios",
                   "--release", ",".join(services), "--running", ",".join(sorted(running)), f"--release-root={tree}"]
            code = run([*cmd, "-n", str(workers), "--dist", "loadfile"], tree / "e2e", base, end, cut)
            if code == 1:
                print(f"deploy: e2e of {', '.join(docs)} in {env}: once more: {red_ones(cache)}", flush=True)
                code = run([*cmd, "-n", "0", "--last-failed"], tree / "e2e", base, end, cut)
            if code is None:
                return f"not done after {LIMIT_SECONDS // 60} minutes"
            if code not in (0, NO_TESTS):
                return red_ones(cache) or f"pytest ended with code {code}"
            ran |= code == 0
    return "" if ran else "no scenario ran"
