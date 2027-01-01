#!/usr/bin/env python3
"""The local git host of the deploy platform (plans/context-deploy): Gitea, its runners and every write to it."""
import argparse
import base64
import json
import os
import plistlib
import re
import secrets
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SECRET = Path.home() / ".config/agora/gitea-password"
STATE = Path.home() / ".local/share/agora-ci"
AGENTS = Path.home() / "Library/LaunchAgents"
SOURCE = os.environ.get("AGORA_SOURCE", "https://github.com/buidangphuc/agora.git")

IMAGE = "gitea/gitea:1.27.3-rootless@sha256:1c17ecaead42eb3b5391553d8708103a4beb0e86edf5b9ebc1eb269c318845f2"
CONTAINER = "agora-gitea"
ADDRESS = "127.0.0.1:3030"
LOCAL_HOST = re.compile(r"(127\.0\.0\.1|localhost)(:\d+)?")
USER = "ci"
REPOS = ("gitops", "agora", "builds")
ONLY_IN_GITEA = ("envs/*/releases",)
STATE_IN_GITEA = "envs/*/state.yaml"
NOT_PUBLISHED = shutil.ignore_patterns(".DS_Store", "__pycache__", ".pytest_cache")
WRITE_TRIES = 5

RUNNERS = {"local.agora.gitea-runner": ("mac", "runner"), "local.agora.gitea-runner-deploy": ("mac-deploy", "runner-deploy")}
CLEAN_RUNNER = {"local.agora.gitea-runner-clean": ("clean", "runner-clean")}
CLEAN_IMAGE = "agora-ci-go:local"
CI_NETWORK = "agora-ci"
CI_CACHE = "agora-ci-cache"
MIRROR_AGENT = "local.agora.gitea-mirror"
MIRROR_SECONDS = 60
TOOLS = ("gitea-runner", "docker", "git", "go", "node", "uv", "buf", "helm", "yq", "kubectl")


def run(cmd, check=True, env=None, cwd=None, timeout=None):
    res = subprocess.run([str(c) for c in cmd], cwd=cwd, env={**os.environ, **(env or {})}, capture_output=True, text=True, timeout=timeout)
    if check and res.returncode != 0:
        sys.exit(f"gitea: {' '.join(str(c) for c in cmd[:4])} failed: {res.stderr.strip() or res.stdout.strip()}")
    return res


def host():
    name = os.environ.get("GITEA_HOST", ADDRESS)
    if not LOCAL_HOST.fullmatch(name):
        sys.exit(f"gitea: {name} is not a Gitea on this machine")
    return name


def remote(repo):
    return f"http://{host()}/{USER}/{repo}.git"


def password():
    if not SECRET.exists():
        SECRET.parent.mkdir(parents=True, exist_ok=True)
        with open(os.open(SECRET, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "w") as f:
            f.write(secrets.token_urlsafe(32))
    return SECRET.read_text().strip()


def authorization():
    return "Basic " + base64.b64encode(f"{USER}:{password()}".encode()).decode()


def git_env():
    return {
        "GIT_TERMINAL_PROMPT": "0",
        "GIT_CONFIG_COUNT": "1",
        "GIT_CONFIG_KEY_0": f"http.http://{host()}/.extraHeader",
        "GIT_CONFIG_VALUE_0": f"Authorization: {authorization()}",
    }


def write(message, change, repo="gitops"):
    env = git_env()
    for _ in range(WRITE_TRIES):
        with tempfile.TemporaryDirectory() as scratch:
            tree = Path(scratch) / "repo"
            run(["git", "clone", "-q", remote(repo), tree], env=env)
            run(["git", "checkout", "-q", "-B", "main"], cwd=tree)
            change(tree)
            run(["git", "add", "-A"], cwd=tree)
            if run(["git", "status", "--porcelain"], cwd=tree).stdout == "":
                return False
            run(["git", "-c", "user.name=ci", "-c", "user.email=ci@local", "-c", "maintenance.auto=false", "commit", "-q", "-m", message], cwd=tree)
            pushed = run(["git", "push", "-q", "origin", "HEAD:refs/heads/main"], check=False, env=env, cwd=tree)
            if pushed.returncode == 0:
                return True
            if not re.search(r"rejected|failed to update ref|cannot lock ref", pushed.stderr):
                sys.exit(f"gitea: push to {repo} failed: {pushed.stderr.strip()}")
    sys.exit(f"gitea: {repo} changed during each of {WRITE_TRIES} tries")


def read(look, repo="gitops"):
    with tempfile.TemporaryDirectory() as scratch:
        tree = Path(scratch) / "repo"
        run(["git", "clone", "-q", remote(repo), tree], env=git_env())
        return look(tree)


def publish(root=ROOT):
    source = Path(root) / "infra/gitops"

    def replace_tree(tree):
        with tempfile.TemporaryDirectory() as scratch:
            kept = [p.relative_to(tree) for pattern in ONLY_IN_GITEA for p in tree.glob(pattern) if p.is_dir()]
            states = {p.relative_to(tree): p.read_text() for p in tree.glob(STATE_IN_GITEA)}
            for name in kept:
                shutil.copytree(tree / name, Path(scratch) / name)
            for entry in tree.iterdir():
                if entry.name == ".git":
                    continue
                if entry.is_dir() and not entry.is_symlink():
                    shutil.rmtree(entry)
                else:
                    entry.unlink()
            shutil.copytree(source, tree, symlinks=True, ignore=NOT_PUBLISHED, dirs_exist_ok=True)
            for name in kept:
                shutil.rmtree(tree / name, ignore_errors=True)
                shutil.copytree(Path(scratch) / name, tree / name)
            for name, state in states.items():
                if (tree / name).exists():
                    (tree / name).write_text(state)

    head = run(["git", "rev-parse", "--short", "HEAD"], check=False, cwd=root).stdout.strip() or "local"
    changed = write(f"gitops: publish {head}", replace_tree)
    print("gitea: gitops published" if changed else "gitea: gitops has nothing to publish")


def mirror(source=SOURCE):
    env, cache = git_env(), STATE / "agora.git"
    if not cache.exists():
        run(["git", "init", "-q", "--bare", cache])
    run(["git", "fetch", "-q", "--no-tags", source, "+refs/heads/main:refs/heads/main"], env=env, cwd=cache)
    new = run(["git", "rev-parse", "refs/heads/main"], cwd=cache).stdout.strip()
    old = run(["git", "ls-remote", remote("agora"), "refs/heads/main"], env=env, cwd=cache).stdout.split("\t")[0]
    if old == new:
        return
    if old and run(["git", "merge-base", "--is-ancestor", old, new], check=False, cwd=cache).returncode != 0:
        sys.exit(f"gitea: main of {USER}/agora diverged from GitHub ({old[:12]} is not in {new[:12]}); nothing was pushed")
    run(["git", "push", "-q", remote("agora"), f"{new}:refs/heads/main"], env=env, cwd=cache)
    print(f"gitea: agora main at {new[:12]}", flush=True)


def container_state():
    res = run(["docker", "inspect", "-f", "{{.State.Status}} {{.Config.Image}}", CONTAINER], check=False)
    return tuple(res.stdout.split()) if res.returncode == 0 else None


def wait_ready():
    for _ in range(60):
        try:
            with urllib.request.urlopen(f"http://{host()}/api/healthz", timeout=3) as res:
                if res.status == 200:
                    return
        except OSError:
            pass
        time.sleep(2)
    sys.exit(f"gitea: no answer on http://{host()} (docker logs {CONTAINER})")


def ensure_user():
    account = f'--username {USER} --password "$GITEA_CI_PASSWORD" --must-change-password=false'
    script = (
        f"if gitea admin user list | awk '{{print $2}}' | grep -qx {USER}; "
        f"then gitea admin user change-password {account}; "
        f"else gitea admin user create --admin --email ci@local {account}; fi"
    )
    run(["docker", "exec", "-e", "GITEA_CI_PASSWORD", CONTAINER, "sh", "-c", script], env={"GITEA_CI_PASSWORD": password()})


def ensure_repos():
    for repo in REPOS:
        body = json.dumps({"name": repo, "private": False, "default_branch": "main", "auto_init": False}).encode()
        headers = {"Authorization": authorization(), "Content-Type": "application/json"}
        try:
            urllib.request.urlopen(urllib.request.Request(f"http://{host()}/api/v1/user/repos", body, headers), timeout=10).close()
        except urllib.error.HTTPError as e:
            if e.code != 409:
                sys.exit(f"gitea: creating {repo} failed with HTTP {e.code}")


def up():
    state, joined = container_state(), []
    if state and state[1] != IMAGE:
        joined = networks()
        run(["docker", "rm", "-f", CONTAINER])
        state = None
    if not state:
        settings = {
            "database__DB_TYPE": "sqlite3",
            "server__ROOT_URL": "http://localhost:3030/",
            "server__DISABLE_SSH": "true",
            "security__INSTALL_LOCK": "true",
            "service__DISABLE_REGISTRATION": "true",
            "actions__ENABLED": "true",
        }
        cmd = ["docker", "run", "-d", "--name", CONTAINER, "--restart=always", "-p", f"{ADDRESS}:3000",
               "-v", "agora-gitea-data:/var/lib/gitea", "-v", "agora-gitea-config:/etc/gitea"]
        for key, value in settings.items():
            cmd += ["-e", f"GITEA__{key}={value}"]
        run([*cmd, IMAGE])
    elif state[0] != "running":
        run(["docker", "start", CONTAINER])
    wait_ready()
    ensure_user()
    ensure_repos()
    ensure_network()
    for network in joined:
        join(network)
    print("gitea: http://localhost:3030")


def networks():
    return list(json.loads(run(["docker", "inspect", "-f", "{{json .NetworkSettings.Networks}}", CONTAINER]).stdout))


def join(network):
    if network not in networks():
        run(["docker", "network", "connect", network, CONTAINER])


def ensure_network():
    if run(["docker", "network", "inspect", CI_NETWORK], check=False).returncode != 0:
        run(["docker", "network", "create", CI_NETWORK])
    join(CI_NETWORK)


def connect():
    join("kind")
    run(["kubectl", "--context", "kind-marketplace", "apply", "-f", ROOT / "infra/cluster/gitea/gitea.yaml"])


def agent(name, args, path, **extra):
    logs = STATE / "logs"
    logs.mkdir(parents=True, exist_ok=True)
    AGENTS.mkdir(parents=True, exist_ok=True)
    target, domain = AGENTS / f"{name}.plist", f"gui/{os.getuid()}"
    target.write_bytes(plistlib.dumps({
        "Label": name, "ProgramArguments": [str(a) for a in args], "RunAtLoad": True, "WorkingDirectory": str(STATE),
        "EnvironmentVariables": {"PATH": path}, "StandardOutPath": str(logs / f"{name}.log"),
        "StandardErrorPath": str(logs / f"{name}.log"), **extra,
    }))
    run(["launchctl", "bootout", f"{domain}/{name}"], check=False)
    run(["launchctl", "bootstrap", domain, target])


def register(program, label, home, settings):
    home.mkdir(parents=True, exist_ok=True)
    home.chmod(0o700)
    registration, config = home / "registration.json", home / "config.yaml"
    runner = {"file": str(registration), "capacity": 1, "labels": [label], **settings.pop("runner")}
    config.write_text(json.dumps({"runner": runner, "cache": {"enabled": False}, **settings}, indent=2) + "\n")
    if not registration.exists():
        token = run(["docker", "exec", CONTAINER, "gitea", "actions", "generate-runner-token", "--scope", f"{USER}/agora"]).stdout.strip()
        run([program, "-c", config, "register", "--no-interactive", "--instance", f"http://{ADDRESS}",
             "--name", label.split(":")[0], "--labels", label], env={"GITEA_RUNNER_REGISTRATION_TOKEN": token}, cwd=home)
    return config


def host_runner(program, label, home):
    return register(program, f"{label}:host", home, {"runner": {"timeout": "3h"}, "host": {"workdir_parent": str(home / "work")}})


def clean_runner(program, label, home):
    return register(program, f"{label}:docker://{CLEAN_IMAGE}", home, {
        "runner": {"timeout": "1h"},
        "container": {
            "network": CI_NETWORK, "docker_host": "-", "privileged": False, "options": "--cpus=6 --memory=5g",
            "valid_volumes": [CI_CACHE], "force_pull": False,
        },
    })


def runner_install():
    found = {tool: shutil.which(tool) or "" for tool in TOOLS}
    missing = [tool for tool, path in found.items() if not path]
    if missing:
        sys.exit(f"gitea: missing programs: {', '.join(missing)} (brew install <name>)")
    path = ":".join(dict.fromkeys([*(str(Path(p).parent) for p in found.values()), "/usr/bin", "/bin", "/usr/sbin", "/sbin"]))
    configs = {name: host_runner(found["gitea-runner"], label, STATE / folder) for name, (label, folder) in RUNNERS.items()}
    configs |= {name: clean_runner(found["gitea-runner"], label, STATE / folder) for name, (label, folder) in CLEAN_RUNNER.items()}
    program = STATE / "gitea.py"
    shutil.copyfile(__file__, program)
    for name, config in configs.items():
        agent(name, [found["gitea-runner"], "-c", config, "daemon"], path, KeepAlive=True)
    agent(MIRROR_AGENT, ["/usr/bin/python3", program, "mirror"], path, StartInterval=MIRROR_SECONDS)
    print("gitea: runners and poller are installed")


def runner_uninstall():
    for name in (*RUNNERS, *CLEAN_RUNNER, MIRROR_AGENT):
        run(["launchctl", "bootout", f"gui/{os.getuid()}/{name}"], check=False)
        (AGENTS / f"{name}.plist").unlink(missing_ok=True)
    print("gitea: runners and poller are removed")


def down():
    runner_uninstall()
    run(["docker", "stop", CONTAINER], check=False)
    print("gitea: stopped, its volumes are kept")


def status():
    print("container:", " ".join(container_state() or ["absent"]))
    for name in (*RUNNERS, *CLEAN_RUNNER, MIRROR_AGENT):
        loaded = run(["launchctl", "print", f"gui/{os.getuid()}/{name}"], check=False).returncode == 0
        print(f"{name}:", "loaded" if loaded else "absent")


COMMANDS = {
    "up": up, "connect": connect, "publish": publish, "mirror": mirror, "down": down, "status": status,
    "runner-install": runner_install, "runner-uninstall": runner_uninstall,
}

if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=sorted(COMMANDS))
    COMMANDS[parser.parse_args().command]()
