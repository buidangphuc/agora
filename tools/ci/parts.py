#!/usr/bin/env python3
"""The CI of each part (plans/ci-box): `plan` names the parts that a branch changed, `run` checks them in the job container."""
import argparse
import json
import os
import re
import shlex
import subprocess
import sys
import urllib.request
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[2]
GITEA = "http://agora-gitea:3000/api/v1/repos/ci/agora"
KINDS = ("go", "python", "web")
CHECK = re.compile(r"^ci / (plan|go|python|web) \(push\)$")
LOOK_BACK = 20
DOCS = re.compile(r"(^|/)(README|AGENTS|CLAUDE|CHANGELOG)\.md$|(^|/)docs/.*\.md$|(^|/)FEATURES\.yaml$")
SHARED_FILES = {"go.mod": "packages/go", "go.sum": "packages/go", "package.json": "packages/web", "package-lock.json": "packages/web"}
COMPILE = {"go": ("packages/go", "contracts"), "web": ("packages/web", "contracts")}
PLUGINS = {"protocolbuffers/go": "protoc-gen-go", "grpc/go": "protoc-gen-go-grpc", "connectrpc/go": "protoc-gen-connect-go"}
UNFORMATTED = """files=$(git ls-files -z -- '*.go' | xargs -0 -r gofmt -l); [ -z "$files" ] || { echo "gofmt: $files"; exit 1; }"""


def git(*args, root=ROOT):
    return subprocess.run(["git", *args], cwd=root, check=True, capture_output=True, text=True).stdout.strip()


def checks(root=ROOT):
    """{kind: {folder: commands}} of every ci.yaml; the folder of a Python unit is the unit."""
    found = {kind: {} for kind in KINDS}
    for file in sorted(root.glob("*/ci.yaml")) + sorted(root.glob("*/*/ci.yaml")) + sorted(root.glob("*/*/*/ci.yaml")):
        part = file.parent.relative_to(root).as_posix()
        for kind, commands in ((yaml.safe_load(file.read_text()) or {}).get("checks") or {}).items():
            if isinstance(commands, dict):
                found[kind].update({(file.parent / unit).relative_to(root).as_posix(): given for unit, given in commands.items()})
            else:
                found[kind][part] = commands
    return found


def under(file, folder):
    return file.startswith(f"{folder}/")


def selected(files, known):
    files = [f"{SHARED_FILES[f]}/{f}" if f in SHARED_FILES else f for f in files if not DOCS.search(f)]
    owners = {f: max((p for folders in known.values() for p in folders if under(f, p)), key=len, default="") for f in files}
    plan = {kind: [folder for folder in folders if folder in owners.values()] for kind, folders in known.items()}
    for kind, shared in COMPILE.items():
        plan[f"compile_{kind}"] = ["true"] if any(under(f, folder) for f in files for folder in shared) else []
    return plan


def state_of(commit):
    """green, red, or none when no check of this workflow ran on the commit."""
    try:
        with urllib.request.urlopen(f"{GITEA}/commits/{commit}/status", timeout=10) as answer:
            statuses = json.load(answer).get("statuses") or []
    except (OSError, ValueError) as error:
        print(f"ci: the status of {commit[:12]} is not known: {error}", file=sys.stderr)
        return "red"
    found = {s["context"]: s["status"] for s in statuses if CHECK.match(s["context"])}
    if not found:
        return "none"
    return "green" if set(found.values()) <= {"success", "skipped"} else "red"


def base_of_main(root=ROOT, state=state_of):
    """The newest older commit of main whose checks were green, and whether the merged branch proved the same tree since then."""
    parents = git("rev-list", "--parents", "-n", "1", "HEAD", root=root).split()[1:]
    older = git("rev-list", "--first-parent", "-n", str(LOOK_BACK), "HEAD^1", root=root).splitlines()
    base = next((c for c in older if state(c) != "red"), older[-1])
    same = len(parents) == 2 and git("rev-parse", "HEAD^{tree}", root=root) == git("rev-parse", f"{parents[1]}^{{tree}}", root=root)
    return base, same and base == parents[0] and state(parents[1]) == "green"


def plan(base, merged, root=ROOT):
    tested = False
    if merged:
        base, tested = base_of_main(root)
        print(f"ci: compared with {base[:12]}{'; this tree was green on its branch, nothing is tested again' if tested else ''}", file=sys.stderr)
    files = [] if tested else git("diff", "--name-only", "--no-renames", f"{base}...HEAD", root=root).splitlines()
    for key, value in {**selected(files, checks(root)), "base": [base]}.items():
        print(f"{key}={' '.join(value)}")


def go_stubs():
    data = yaml.safe_load((ROOT / "contracts/buf.gen.yaml").read_text())
    for plugin in data["plugins"]:
        if remote := plugin.pop("remote", None):
            plugin["local"] = PLUGINS[remote.removeprefix("buf.build/").partition(":")[0]]
    return [f"cd contracts && buf generate --template {shlex.quote(json.dumps(data))}"]


def prepare(kind):
    if kind == "go":
        return go_stubs()
    if kind == "web":
        return ["npm ci --ignore-scripts --no-audit --no-fund", "npm rebuild @bufbuild/buf", "npm run proto -w @fe-platform/contract"]
    return []


def commands_of(kind, folder, given):
    if given != "default":
        return given
    if kind == "go":
        return [UNFORMATTED, "go vet ./...", "go test -race -timeout 10m ./..."]
    return ["npm run check"]


def secrets(base, folder):
    return shlex.join(["gitleaks", "git", "--no-banner", "--redact", "--config", ".gitleaks.toml", f"--log-opts={base}..HEAD -- {folder}", "."])


def compiles(kind, known):
    if kind == "go":
        return [(".", ["go vet ./..."])]
    return [(folder, ["npm run typecheck"]) for folder in known["web"] if folder.startswith("apps/")]


def shell(command, folder):
    print(f"$ {command if len(command) < 200 else command[:197] + '...'}", flush=True)
    return subprocess.call(["bash", "-euo", "pipefail", "-c", command], cwd=ROOT / folder) == 0


def run(kind, folders, base, compile_all):
    known, red = checks(), []
    os.environ["BASE"] = base
    if missing := [f for f in folders if f not in known[kind]]:
        sys.exit(f"ci: no {kind} checks for {', '.join(missing)}")
    if not all(shell(command, ".") for command in prepare(kind)):
        sys.exit(f"ci: the {kind} job could not be prepared")
    work = [(f, commands_of(kind, f, known[kind][f])) for f in folders]
    for folder, commands in work:
        print(f"\n=== {folder}", flush=True)
        if not (shell(secrets(base, folder), ".") and all(shell(c, folder) for c in commands)):
            red.append(folder)
    for folder, commands in compiles(kind, known) if compile_all else []:
        if folder in folders:
            continue
        print(f"\n=== {folder}: compiles", flush=True)
        if not all(shell(c, folder) for c in commands):
            red.append(f"{folder} (compile)")
    print(f"\n{kind}: {'red: ' + ', '.join(red) if red else 'green'}", flush=True)
    return 1 if red else 0


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    one = commands.add_parser("plan")
    one.add_argument("--merged", action="store_true")
    two = commands.add_parser("run")
    two.add_argument("kind", choices=KINDS)
    two.add_argument("folders", nargs="*")
    two.add_argument("--compile", default="")
    for command in (one, two):
        command.add_argument("--base", default=os.environ.get("BASE", "origin/main"))
    args = parser.parse_args()
    sys.exit(plan(args.base, args.merged) if args.command == "plan" else run(args.kind, args.folders, args.base, bool(args.compile)))
