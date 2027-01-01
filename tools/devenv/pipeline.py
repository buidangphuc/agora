#!/usr/bin/env python3
"""What a merge starts (plans/context-deploy): the CI of the contexts it changed, the releases an environment gets by itself, and the check of each ci.yaml."""
import argparse
import json
import os
import re
import subprocess
import sys

import yaml

import agora_env as ae
import ci
import deploy
import gitea
import release_e2e

MODES = ("auto", "manual")
AUTOMATIC = ("dev",)
FIRST = (deploy.PLATFORM, "audit", "identity", "payment", "shop")
CHANGED = "changed"
LOOK_SECONDS = 10
CODE = ("*.go", "*.py", "*.ts", "*.tsx", "*.js", "*.mjs", "*.json", "*.toml")
QUOTED = re.compile(r"""["'][^"'\s]*\bcontexts/([a-z]+)/""")
BORROWED = {
    "contexts/ai/recsys/tests/test_erasure_compose.py",
    "edge/gateway/internal/chatfeed/feed_test.go",
    "units.yaml: eval {analytics}/internal/export/testdata/",
    "units.yaml: featurestore {analytics}/internal/export/testdata/",
    "units.yaml: gateway {chat}/internal/events/testdata/",
    "units.yaml: logistics {order}/internal/events/testdata/",
    "units.yaml: order {payment}/internal/payment/testdata/",
    "units.yaml: payment {identity}/internal/identity/testdata/",
    "units.yaml: payment {order}/internal/events/testdata/",
    "units.yaml: recsys {analytics}/internal/config/config.go",
    "units.yaml: search {modelserve}/tests/golden/",
}
RULE = "a context may use only its own folder and the shared inputs"
GITOPS = "infra/gitops"


def services(root, env):
    folder = root / GITOPS / "envs" / env / "services"
    found = {name: [s for s in all_ if (folder / f"{s}.yaml").exists()] for name, all_ in deploy.releases(root).items()}
    return {name: found[name] for name in sorted(found, key=lambda n: (n not in ae.unit_map(root).contexts, n)) if found[name]}


def contexts(root, env):
    return list(services(root, env))


def ci_file(root, name):
    units = ae.unit_map(root)
    folder = f"contexts/{name}" if name in units.contexts else units.path("gateway" if name == "edge" else name)
    return f"{folder}/ci.yaml"


def ci_errors(root, name, needed):
    path = ci_file(root, name)
    if not (root / path).exists():
        return [f"{path} is missing"]
    data = yaml.safe_load((root / path).read_text())
    if not isinstance(data, dict) or not isinstance(data.get("environments"), dict):
        return [f"{path} is not a mapping with environments"]
    found = [f"{path}: unknown key {key}" for key in data if key not in ("checks", "environments")]
    for env, entry in data["environments"].items():
        if env not in needed:
            found.append(f"{path}: {name} has no settings in environment {env}")
        elif not isinstance(entry, dict) or set(entry) != {"deploy"} or entry["deploy"] not in MODES:
            found.append(f"{path}: {env} is {entry}; use deploy: {' or '.join(MODES)}")
        elif entry["deploy"] == "auto" and env not in AUTOMATIC:
            found.append(f"{path}: {env} accepts only deploy: manual")
    return found + [f"{path}: environment {env} is missing" for env in needed if env not in data["environments"]]


def foreign(name, text):
    return sorted(set(QUOTED.findall(text)) - {name})


def independence_errors(root):
    units, found, used = ae.unit_map(root), [], set()
    for path in gitea.run(["git", "ls-files", "--", *(f":(glob){top}/**/{kind}" for top in ("contexts", "edge") for kind in CODE)], cwd=root).stdout.splitlines():
        top, own = path.split("/")[:2]
        for other in foreign(own if top == "contexts" else None, (root / path).read_text(errors="replace")):
            used.add(path)
            if path not in BORROWED:
                found.append(f"{path} uses contexts/{other}; {RULE}")
    for unit in units.units.values():
        own = units.context(unit)
        for item in units.inputs.get(unit.final_id, []):
            for other in foreign(own, f'"{units.expand(item)}"'):
                used.add(entry := f"units.yaml: {unit.final_id} {item}")
                if entry not in BORROWED:
                    found.append(f"units.yaml: inputs of {unit.final_id} use contexts/{other}; {RULE}")
    return found + [f"{path} uses no other context any more; remove it from BORROWED" for path in sorted(BORROWED - used)]


def errors(root):
    needed = {}
    for env in deploy.environments(root):
        for name in contexts(root, env):
            needed.setdefault(name, []).append(env)
    return [e for name, envs in needed.items() for e in ci_errors(root, name, envs)] + independence_errors(root)


def mode(root, name, env):
    return "auto" if name == deploy.PLATFORM else yaml.safe_load((root / ci_file(root, name)).read_text())["environments"][env]["deploy"]


def settings_of(root, env, name, names):
    here = f"{GITOPS}/envs/{env}"
    if name == deploy.PLATFORM:
        stores = yaml.safe_load((root / here / "stores.yaml").read_text())["stores"]
        return [f"{here}/stores.yaml", *(f"{GITOPS}/platform/{s}" for s in ["Chart.yaml", "values.yaml", "templates", *stores.strip("{}").split(",")])]
    return [f"{GITOPS}/chart", f"{GITOPS}/envs/common.yaml", f"{here}/values.yaml", *(f"{folder}/services/{s}.yaml" for folder in (GITOPS, here) for s in names)]


def same_images(root, env, names, doc, build, off):
    if doc.get("status") != "healthy" or not build or deploy.unbuilt(root, names, build, off):
        return False
    made = {s["name"]: s["images"][env] for s in build["services"] if env in s["images"]}
    return made == {s["name"]: {key: s[key] for key in ("tag", "migrateTag")} for s in doc["services"]}


def due(root, env, name, names, docs, build=None, off=()):
    tried = [c for d in docs for c in (d.get("commit"), d.get("rolledBackAt")) if c and deploy.ancestor(root, c, "HEAD")]
    if not tried or not deploy.ancestor(root, docs[0].get("commit", ""), "HEAD"):
        return True
    newest = tried[0]
    for commit in tried:
        if deploy.ancestor(root, newest, commit):
            newest = commit
    if docs[0].get("status") == "pending" and docs[0]["commit"] == newest:
        return True
    settings = settings_of(root, env, name, names)
    if gitea.run(["git", "diff", "--name-only", "--no-renames", newest, "HEAD", "--", *settings], cwd=root).stdout:
        return True
    if not names or not deploy.changed_services(root, names, {"commit": newest, "services": [{"name": s} for s in names]}):
        return False
    if same_images(root, env, names, docs[0], build, off):
        print(f"pipeline: {name} has the same images; not released", flush=True)
        return False
    return True


def newer_main(root):
    try:
        shown = gitea.run(["git", "ls-remote", gitea.remote("agora"), "refs/heads/main"], check=False, env=gitea.git_env(), cwd=root, timeout=LOOK_SECONDS)
        head = gitea.run(["git", "rev-parse", "HEAD"], check=False, cwd=root)
    except (OSError, SystemExit, subprocess.TimeoutExpired):
        return ""
    if shown.returncode != 0 or head.returncode != 0 or not shown.stdout.split():
        return ""
    newest = shown.stdout.split()[0]
    return "" if newest == head.stdout.strip() else newest


def superseded(newest, what):
    print(f"pipeline: main is at {newest[:9]}; its run {what} the rest", flush=True)


def untested_file(env):
    return release_e2e.VENV.with_name(f"untested-{env}.json")


def untested(env):
    try:
        found = json.loads(untested_file(env).read_text())
    except (OSError, ValueError):
        return []
    return [n for n in found if isinstance(n, str)] if isinstance(found, list) else []


def keep_untested(env, names):
    file = untested_file(env)
    file.parent.mkdir(parents=True, exist_ok=True)
    part = file.with_suffix(".part")
    part.write_text(json.dumps(sorted(set(names))))
    part.replace(file)


def build(name=CHANGED, root=ae.REPO):
    if wrong := errors(root):
        sys.exit("pipeline: " + "\n".join(wrong))
    known = {context: found for context, all_ in deploy.releases(root).items() if (found := sorted(s for s in all_ if deploy.environments_of(root, s)))}
    if name not in (CHANGED, *known):
        sys.exit(f"pipeline: {name} has nothing to build (known: {', '.join(sorted(known))})")
    failed, done = [], []
    for context in known if name == CHANGED else [name]:
        if name == CHANGED and (newest := newer_main(root)):
            superseded(newest, "builds")
            if out := os.environ.get("GITHUB_OUTPUT"):
                with open(out, "a") as f:
                    f.write("superseded=true\n")
            break
        try:
            if ci.run(root, context, known[context], again=name != CHANGED):
                done.append(context)
        except SystemExit as e:
            print(e, flush=True)
            failed.append(context)
    print(f"pipeline: green builds: {' '.join(done) or 'none is new'}", flush=True)
    if failed:
        sys.exit(f"pipeline: no green build: {' '.join(failed)}")


def is_on(env):
    return gitea.read(lambda tree: deploy.is_on(tree, env))


def auto(env, root=ae.REPO):
    if env not in AUTOMATIC:
        sys.exit(f"pipeline: {env} is released by the form only")
    if not deploy.running():
        print(f"pipeline: {env} does not run on this machine; nothing is released")
        return
    if wrong := errors(root):
        sys.exit("pipeline: " + "\n".join(wrong))
    if not is_on(env):
        print(f"pipeline: {env} is off; nothing is released")
        return
    known = {deploy.PLATFORM: [], **services(root, env)}
    builds = gitea.read(lambda tree: {n: deploy.newest_build(root, tree, n) for n in known if n != deploy.PLATFORM}, deploy.BUILDS)
    turned_off = deploy.switched_off(root)
    wanted = gitea.read(lambda tree: [n for n, names in known.items() if due(root, env, n, names, list(deploy.history(tree, env, n)), builds.get(n), turned_off)])
    waiting = [n for n in untested(env) if n in known and n != deploy.PLATFORM]
    failed, off, newest = [], False, ""

    def outdated():
        nonlocal newest
        newest = newer_main(root)
        return bool(newest)

    for name in sorted(wanted, key=lambda n: FIRST.index(n) if n in FIRST else len(FIRST)):
        if mode(root, name, env) == "manual":
            print(f"pipeline: {name} waits for the form")
            continue
        if outdated():
            break
        if off := not is_on(env):
            break
        print(f"pipeline: releasing {name}", flush=True)
        try:
            docs = deploy.deploy(env, [name], root, may_switch=False, e2e=False)
            waiting += [n for n in docs if n != deploy.PLATFORM and n not in waiting]
            keep_untested(env, waiting)
        except deploy.EnvironmentOff as e:
            print(e, flush=True)
            off = True
            break
        except deploy.NotBuilt as e:
            print(e, flush=True)
        except SystemExit as e:
            print(e, flush=True)
            failed.append(name)
            if name == deploy.PLATFORM:
                break
    red = ""
    if waiting and deploy.PLATFORM not in failed and not newest and not off and not (off := not is_on(env)) and not outdated():
        docs = gitea.read(lambda tree: {n: d for n, d in deploy.newest_releases(tree, env).items() if n in waiting})
        try:
            red = deploy.red_after_release(root, env, docs, outdated)
        except release_e2e.Stopped:
            pass
        else:
            if not isinstance(red, release_e2e.CouldNotRun):
                keep_untested(env, [])
    if wrong := [*([f"not released: {' '.join(failed)}"] if failed else []), *([red] if red else [])]:
        sys.exit(f"pipeline: {'; '.join(wrong)}")
    if off:
        print(f"pipeline: {env} is off; nothing more is released")
        return
    if newest:
        superseded(newest, "releases and tests")
        return
    print("pipeline: done" if wanted or waiting else "pipeline: nothing changed")


def check(root=ae.REPO):
    if found := errors(root):
        sys.exit("\n".join(f"ERROR: {e}" for e in found))
    print("ci.yaml: OK")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("check")
    commands.add_parser("ci").add_argument("context", nargs="?", default=CHANGED, help="build this context again, also without a change")
    commands.add_parser("auto").add_argument("env")
    args = parser.parse_args()
    {"check": check, "ci": lambda: build(args.context), "auto": lambda: auto(args.env)}[args.command]()
