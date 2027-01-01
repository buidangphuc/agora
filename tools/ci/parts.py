#!/usr/bin/env python3
"""The CI: `plan` names the parts that a branch changed, `run` checks them `repo` checks the whole repository and `tools` tests its tools, in a job container."""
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
CHECK = re.compile(r"^ci / (plan|repo|tools|go|python|web) \(push\)$")
LOOK_BACK = 20
CI_CACHE = Path("/cache")
GO_CACHE_LIMIT = 5 * 10**9
DOCS = re.compile(r"(^|/)(README|AGENTS|CLAUDE|CHANGELOG)\.md$|(^|/)docs/.*\.md$|(^|/)FEATURES\.yaml$")
TOOLED = re.compile(r"^(tools|infra|e2e|\.gitea|\.claude)/|^(units|compose|asdlc\.config)\.yaml$|^Makefile$|(^|/)(ci\.yaml|[\w.]*Dockerfile[\w.]*|package-lock\.json|uv\.lock|go\.sum)$")
SHARED_FILES = {"go.mod": "packages/go", "go.sum": "packages/go", "package.json": "packages/web", "package-lock.json": "packages/web"}
COMPILE = {"go": ("packages/go", "contracts"), "web": ("packages/web", "contracts")}
PLUGINS = {"protocolbuffers/go": "protoc-gen-go", "grpc/go": "protoc-gen-go-grpc", "connectrpc/go": "protoc-gen-connect-go"}
LINT = f'go tool golangci-lint run --config {ROOT}/packages/go/.golangci.yml --new-from-merge-base="$BASE" ./...'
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
    whole = {"repo": not tested, "tools": any(TOOLED.search(f) and not DOCS.search(f) for f in files)}
    chosen = {**selected(files, checks(root)), **{name: ["true"] * on for name, on in whole.items()}, "base": [base]}
    for key, value in chosen.items():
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
        return [UNFORMATTED, "go vet ./...", LINT, "go test -race -timeout 10m ./..."]
    return ["npm run check"]


def secrets(base, folder):
    return shlex.join(["gitleaks", "git", "--no-banner", "--redact", "--config", ".gitleaks.toml", f"--log-opts={base}..HEAD -- {folder}", "."])


def compiles(kind, known):
    if kind == "go":
        return [(".", ["go vet ./..."])]
    return [(folder, ["npm run typecheck"]) for folder in known["web"] if folder.startswith("apps/")]


def shell(command, folder, **env):
    print(f"$ {command if len(command) < 200 else command[:197] + '...'}", flush=True)
    return subprocess.call(["bash", "-euo", "pipefail", "-c", command], cwd=ROOT / folder, env={**os.environ, **env}) == 0


def repo_checks(base):
    return {
        "unit map and counts": f"python3 tools/asdlc/units.py --check --base {base}",
        "drift": "python3 tools/asdlc/repo_doctor.py",
        "ci.yaml and contexts": "python3 tools/devenv/pipeline.py check",
        "proof lines": "python3 tools/asdlc/spec_proofs.py",
        "no real carrier names": "python3 tools/asdlc/carrier_names.py",
        "new migrations": f"python3 tools/asdlc/sql_check.py --base {base}",
        "routing": "python3 tools/asdlc/asdlc_config.py --check",
        "feature manifests": "python3 e2e/scripts/features.py --strict",
        "own services are not mocked": f"python3 tools/asdlc/no_self_mock.py --base {base}",
        "dashboards": "python3 infra/observability/check_dashboards.py",
        "changed specs": f"bash tools/asdlc/spec_job.sh {base}",
    }


NOT_IN_A_JOB = ("e2e/scripts/tests/test_failure_screenshot.py", "tools/asdlc/tests/test_finetune_import_secrets.py")


def tools_checks(base):
    pytest = "e2e/.venv/bin/python -m pytest -q -p no:cacheprovider -n 6 --ignore-glob='*/fixtures/*'"
    return {
        "python of the tools": "uv sync -q --frozen --all-extras --python 3.12 --project e2e",
        "tests of the tools": f"{pytest} tools/asdlc/tests tools/seed/tests e2e/scripts/tests " + " ".join(f"--ignore={f}" for f in NOT_IN_A_JOB),
        "tests of the manifests": f"{pytest} infra/gitops/tests",
        "vulnerable dependencies, a warning": "trivy fs -q --cache-dir /cache/trivy --severity HIGH,CRITICAL --ignore-unfixed --ignorefile .trivyignore.yaml --skip-dirs e2e/.venv --exit-code 1 . || echo 'trivy: findings, advisory'",
    }


def whole(kind, base):
    base, red = git("merge-base", base, "HEAD"), []
    for name, command in WHOLE[kind](base).items():
        print(f"\n=== {name}", flush=True)
        if not shell(command, "."):
            red.append(name)
    print(f"\n{kind}: {'red: ' + ', '.join(red) if red else 'green'}", flush=True)
    return 1 if red else 0


WHOLE = {"repo": repo_checks, "tools": tools_checks}


def trim_go_cache(folder, limit):
    files = sorted(((s.st_mtime, s.st_size, f) for f in folder.glob("*/*-[ad]") for s in [f.stat()]), reverse=True)
    kept, gone = 0, 0
    for _, size, file in files:
        if kept + size <= limit:
            kept += size
        else:
            limit = kept
            gone += size
            file.unlink()
    if gone:
        print(f"ci: the Go cache lost {gone / 1e9:.1f} GB that was not used for the longest time, {kept / 1e9:.1f} GB stay", flush=True)


def run(kind, folders, base, compile_all):
    known, red = checks(), []
    base = git("merge-base", base, "HEAD")
    if missing := [f for f in folders if f not in known[kind]]:
        sys.exit(f"ci: no {kind} checks for {', '.join(missing)}")
    if not all(shell(command, ".") for command in prepare(kind)):
        sys.exit(f"ci: the {kind} job could not be prepared")
    work = [(f, commands_of(kind, f, known[kind][f])) for f in folders]
    for folder, commands in work:
        print(f"\n=== {folder}", flush=True)
        if not (shell(secrets(base, folder), ".") and all(shell(c, folder, BASE=base) for c in commands)):
            red.append(folder)
    for folder, commands in compiles(kind, known) if compile_all else []:
        if folder in folders:
            continue
        print(f"\n=== {folder}: compiles", flush=True)
        if not all(shell(c, folder) for c in commands):
            red.append(f"{folder} (compile)")
    if kind == "go" and CI_CACHE in (cache := Path(os.environ.get("GOCACHE", "."))).parents:
        trim_go_cache(cache, GO_CACHE_LIMIT)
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
    wholes = [commands.add_parser(name) for name in WHOLE]
    for command in (one, two, *wholes):
        command.add_argument("--base", default=os.environ.get("BASE", "origin/main"))
    args = parser.parse_args()
    if args.command == "plan":
        sys.exit(plan(args.base, args.merged))
    sys.exit(whole(args.command, args.base) if args.command in WHOLE else run(args.kind, args.folders, args.base, bool(args.compile)))
