#!/usr/bin/env python3
"""The CI of one context (plans/context-deploy): test and build what changed, push the images of every environment, keep the green build in ci/builds. It deploys nothing."""
import os
import re
import shlex
import subprocess
import sys

import yaml

import agora_env as ae
import deploy
import gitea

BUILT = ("go", "web")
SAME_IMAGE = ("-q", "--provenance=false", "--build-arg", "SOURCE_DATE_EPOCH=0")
ADDRESS = re.compile(r"(?m)^ARG (NEXT_PUBLIC_\w+)")


def test_units(root, services):
    kinds = {ae.unit_map(root).by_name(s).kind for s in services}
    if other := sorted(kinds - set(BUILT)):
        sys.exit(f"ci: only Go services and web apps can be built so far, not {', '.join(other)}")
    names = " ".join(services)
    if subprocess.call(["tools/asdlc/ci_local.sh", *sorted(kinds)], cwd=root, env={**os.environ, "UNITS": names}) != 0:
        sys.exit(f"ci: tests failed: {names}")


def addresses_of(root, env, services):
    found = {}
    for service in services:
        unit = ae.unit_map(root).by_name(service)
        if unit.kind != "web":
            continue
        given = (yaml.safe_load((root / deploy.settings_file(env, service)).read_text()) or {}).get("build") or {}
        wanted = ADDRESS.findall((root / unit.path / "Dockerfile").read_text())
        if missing := [name for name in wanted if not given.get(name)]:
            sys.exit(f"ci: {service} needs {', '.join(missing)} under build in {deploy.settings_file(env, service)}")
        found[service] = {name: given[name] for name in wanted}
    return found


def recipe(dockerfile, args):
    return ["-f", dockerfile, *(part for name, value in args.items() for part in ("--build-arg", f"{name}={value}"))]


def build(root, targets, commit, addresses):
    units = {service: ae.unit_map(root).by_name(service) for service in targets}
    for path in {unit.kind: unit.path for unit in units.values()}.values():
        ae.gen_stubs(root, path)
    recipes, refs, migrations = {}, {}, {}

    def use(image, env, how, suffix=""):
        ref = f"{image}:{commit[:12]}{suffix}"
        recipes[ref], refs[env, image] = how, ref

    for service, envs in targets.items():
        unit = units[service]
        for env in envs:
            if unit.kind == "web":
                use(f"agora-{service}", env, recipe(f"{unit.path}/Dockerfile", addresses[env][service]), f"-{env}")
            else:
                use(f"agora-{service}", env, recipe("infra/docker/go.Dockerfile", {"UNIT": unit.path}))
            if unit.migrations:
                migrations[service] = f"agora-{ae.unit_map(root).context(unit)}-migrations"
                use(migrations[service], env, recipe("infra/docker/migrations.Dockerfile", {"UNIT": os.path.dirname(unit.migrations)}))
    print(f"ci: building {' '.join(recipes)} (waits for the shared build lock)", flush=True)
    script = " && ".join(shlex.join(["docker", "build", *SAME_IMAGE, "-t", ref, *how, "."]) for ref, how in recipes.items())
    ae.run([root / "tools/asdlc/wave/buildlock.sh", "sh", "-c", script], cwd=root, capture=True)
    tags = {(env, image): ae.push_image(ref, f"{env}/{image}") for (env, image), ref in refs.items()}
    ae.run(["docker", "rmi", *recipes], check=False, capture=True)
    return {service: {env: {"tag": tags[env, f"agora-{service}"], "migrateTag": tags[env, migrations.get(service, f"agora-{service}")]} for env in envs}
            for service, envs in targets.items()}


def run(root, name, services, again=False):
    if gitea.run(["git", "status", "--porcelain"], cwd=root).stdout:
        sys.exit("ci: uncommitted changes; a build names the commit it was made from")
    commit = gitea.run(["git", "rev-parse", "HEAD"], cwd=root).stdout.strip()
    old = gitea.read(lambda tree: deploy.newest_build(root, tree, name), deploy.BUILDS)
    changed = list(services) if again else deploy.unbuilt(root, services, old)
    if not changed:
        return False
    print(f"ci: {name}: {' '.join(changed)}", flush=True)
    targets = {service: deploy.environments_of(root, service) for service in changed}
    addresses = {env: addresses_of(root, env, [s for s in changed if env in targets[s]]) for env in deploy.environments(root)}
    test_units(root, changed)
    built = {**{s["name"]: s["images"] for s in (old or {}).get("services", [])}, **build(root, targets, commit, addresses)}
    doc = {"context": name, "commit": commit, "services": [{"name": s, "images": built[s]} for s in services]}
    gitea.write(f"{name}: {commit[:12]}{' again' if again else ''}", lambda tree: (tree / f"{name}.yaml").write_text(yaml.safe_dump(doc, sort_keys=False, width=1000)), deploy.BUILDS)
    return True
