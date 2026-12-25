#!/usr/bin/env python3
"""Release contexts to an environment (plans/context-deploy): test and build what changed, write release files, wait for ArgoCD. Or switch it on and off."""
import argparse
import json
import os
import re
import shlex
import subprocess
import sys
import time

import yaml

import agora_env as ae
import gitea
import required_settings

PLATFORM = "platform"
RELEASED = ("go", "web")
ADDRESS = re.compile(r"(?m)^ARG (NEXT_PUBLIC_\w+)")
NOT_CODE = re.compile(r"(^|/)(README|AGENTS|CLAUDE|CHANGELOG)\.md$|(^|/)docs/.*\.md$|(^|/)ci\.yaml$")
ONLY_IN_GITEA = [":(exclude,glob)envs/*/releases/**", ":(exclude,glob)envs/e2e/initiatives/**", ":(exclude,glob)envs/*/state.yaml"]


class EnvironmentOff(SystemExit):
    def __init__(self, env):
        super().__init__(f"deploy: {env} is off, somebody switched it during this run; nothing was released")


def releases(root):
    units, found = ae.unit_map(root), {}
    for unit in units.of_kind("go", "python", "web"):
        found.setdefault(units.context(unit) or ("edge" if unit.id == "gateway" else unit.id), []).append(unit.name or unit.id)
    return found


def settings_file(env, service):
    return f"infra/gitops/envs/{env}/services/{service}.yaml"


def known_environment(root, env):
    if not (root / "infra/gitops/envs" / env / "stores.yaml").exists():
        sys.exit(f"deploy: unknown environment {env}")


def services_of(root, env, name):
    known = releases(root)
    if name not in known:
        sys.exit(f"deploy: unknown context {name} (known: {', '.join(sorted(known))})")
    found = sorted(s for s in known[name] if (root / settings_file(env, s)).exists())
    if not found:
        sys.exit(f"deploy: {name} has no settings in envs/{env}/services")
    return found


def check_settings(root, env, services):
    units, found = ae.unit_map(root), []
    for service in services:
        unit = units.by_name(service)
        if unit.kind == "go" and (keys := required_settings.missing(root, unit.path, env, service)):
            found.append(f"{service} needs {', '.join(keys)}")
    if found:
        sys.exit(f"deploy: settings are missing in {env}: {'; '.join(found)}; set a value under env in {settings_file(env, '<service>')}, "
                 "or name a secret in secrets.keys of the service and set secrets.enabled")


def is_on(tree, env):
    file = tree / "envs" / env / "state.yaml"
    return not file.exists() or yaml.safe_load(file.read_text())["running"]


def turn(tree, env, on):
    file = tree / "envs" / env / "state.yaml"
    file.parent.mkdir(parents=True, exist_ok=True)
    file.write_text(f"running: {str(on).lower()}\n")


def newest_releases(tree, env):
    return {file.stem: yaml.safe_load(file.read_text()) for file in sorted((tree / "envs" / env / "releases").glob("*.yaml"))}


def config_revision(tree):
    return gitea.run(["git", "log", "-1", "--format=%H", "--", ".", *ONLY_IN_GITEA], cwd=tree).stdout.strip()


def history(tree, env, name):
    path = f"envs/{env}/releases/{name}.yaml"
    for commit in gitea.run(["git", "log", "--format=%H", "--", path], check=False, cwd=tree).stdout.split():
        shown = gitea.run(["git", "show", f"{commit}:{path}"], check=False, cwd=tree)
        if shown.returncode != 0:
            return
        yield yaml.safe_load(shown.stdout)


def healthy(docs):
    return (d for d in docs if d.get("status") == "healthy")


def content(doc):
    return doc["configRevision"], doc.get("stores"), {s["name"]: s["tag"] for s in doc.get("services", [])}


def migrations(doc):
    return {s["name"]: s["migrateTag"] for s in doc.get("services", [])}


def before_current(name, docs):
    newer = docs[0]
    for doc in healthy(docs[1:]):
        if content(doc) != content(docs[0]):
            return doc
        if migrations(doc) != migrations(newer) and doc["commit"] != newer["commit"]:
            sys.exit(f"deploy: only the SQL of {name} differs from the release before it, and a rollback does not undo SQL; release a fix")
        newer = doc
    sys.exit(f"deploy: {name} has no earlier healthy release")


def write_docs(env, docs, message):
    def change(tree):
        if any(doc["status"] == "pending" for doc in docs.values()) and not is_on(tree, env):
            raise EnvironmentOff(env)
        folder = tree / "envs" / env / "releases"
        folder.mkdir(parents=True, exist_ok=True)
        for name, doc in docs.items():
            (folder / f"{name}.yaml").write_text(yaml.safe_dump(doc, sort_keys=False, width=1000))

    gitea.write(f"{env}: {message}", change)


def changed_services(root, env, services, base):
    if not base or not base.get("commit"):
        return list(services)
    diff = gitea.run(["git", "diff", "--name-only", base["commit"], "HEAD"], check=False, cwd=root)
    if diff.returncode != 0:
        return list(services)
    units, files = ae.unit_map(root), diff.stdout.splitlines()
    touched = {u.name or u.id for u in units.affected([f for f in files if not NOT_CODE.search(f)])}
    touched |= {s for s in services if units.by_name(s).kind == "web" and settings_file(env, s) in files}
    released = {s["name"] for s in base.get("services", [])}
    return [s for s in services if s in touched or s not in released]


def test_units(root, services):
    kinds = {ae.unit_map(root).by_name(s).kind for s in services}
    if other := sorted(kinds - set(RELEASED)):
        sys.exit(f"deploy: only Go services and web apps can be released so far, not {', '.join(other)}")
    names = " ".join(services)
    if subprocess.call(["tools/asdlc/ci_local.sh", *sorted(kinds)], cwd=root, env={**os.environ, "UNITS": names}) != 0:
        sys.exit(f"deploy: tests failed: {names}")


def add_secrets(root, env):
    if subprocess.call(["bash", str(root / "infra/cluster/env-secrets.sh"), env]) != 0:
        sys.exit(f"deploy: the secrets of {env} are not complete")


def addresses_of(root, env, services):
    found = {}
    for service in services:
        unit = ae.unit_map(root).by_name(service)
        if unit.kind != "web":
            continue
        given = (yaml.safe_load((root / settings_file(env, service)).read_text()) or {}).get("build") or {}
        wanted = ADDRESS.findall((root / unit.path / "Dockerfile").read_text())
        if missing := [name for name in wanted if not given.get(name)]:
            sys.exit(f"deploy: {service} needs {', '.join(missing)} under build in {settings_file(env, service)}")
        found[service] = {name: given[name] for name in wanted}
    return found


def recipe(dockerfile, args):
    return ["-f", dockerfile, *(part for name, value in args.items() for part in ("--build-arg", f"{name}={value}"))]


def build(root, services, commit, addresses):
    units = {service: ae.unit_map(root).by_name(service) for service in services}
    for path in {unit.kind: unit.path for unit in units.values()}.values():
        ae.gen_stubs(root, path)
    recipes = {f"agora-{service}": recipe(f"{unit.path}/Dockerfile", addresses[service]) if unit.kind == "web"
               else recipe("infra/docker/go.Dockerfile", {"UNIT": unit.path}) for service, unit in units.items()}
    migrations = {service: f"agora-{ae.unit_map(root).context(unit)}-migrations" for service, unit in units.items() if unit.migrations}
    recipes.update({image: recipe("infra/docker/migrations.Dockerfile", {"UNIT": os.path.dirname(units[service].migrations)})
                    for service, image in migrations.items()})
    refs = {image: f"{image}:{commit[:12]}" for image in recipes}
    print(f"deploy: building {' '.join(recipes)} (waits for the shared build lock)", flush=True)
    script = " && ".join(shlex.join(["docker", "build", "-q", "-t", refs[image], *how, "."]) for image, how in recipes.items())
    ae.run([root / "tools/asdlc/wave/buildlock.sh", "sh", "-c", script], cwd=root, capture=True)
    tags = {image: ae.push_image(ref, image) for image, ref in refs.items()}
    ae.run(["docker", "rmi", *refs.values()], check=False, capture=True)
    return {s: {"tag": tags[f"agora-{s}"], "migrateTag": tags[migrations.get(s, f"agora-{s}")]} for s in services}


def running():
    return ae.kube("-n", "argocd", "get", "applicationset", "environment-services", check=False).returncode == 0


def refresh():
    for name in ("environment-platform", "environment-services"):
        ae.kube("-n", "argocd", "annotate", "applicationset", name, "argocd.argoproj.io/application-set-refresh=true", "--overwrite")


def application(env, name):
    res = ae.kube("-n", "argocd", "get", "application", f"{env}-{name}", "-o", "json", check=False)
    return json.loads(res.stdout) if res.returncode == 0 else None


def sources_of(spec):
    return spec.get("sources") or [spec.get("source")]


def running_sync(app):
    operation = (app or {}).get("status", {}).get("operationState", {})
    return operation.get("operation", {}).get("sync", {}) if operation.get("phase") == "Running" else None


def stop_sync(env, name):
    patch = json.dumps({"status": {"operationState": {"phase": "Terminating"}}})
    ae.kube("-n", "argocd", "patch", "application", f"{env}-{name}", "--type", "merge", "-p", patch, check=False)


def problem(app, revision, tag, migrate_tag, on=True):
    if app is None:
        return "no Application yet"
    sources, status = sources_of(app["spec"]), app.get("status", {})
    if any(s["targetRevision"] != revision for s in sources):
        return "waits for the new settings"
    parameters = {p["name"]: p["value"] for s in sources for p in s.get("helm", {}).get("parameters", [])}
    if tag and tag not in parameters.values():
        return "waits for the new image"
    if migrate_tag and parameters.get("migrate.tag") != migrate_tag:
        return "waits for the new migration image"
    if parameters.get("running") != str(on).lower():
        return "waits for the switch"
    operation, synced = status.get("operationState", {}), status.get("sync", {})
    if synced.get("status") != "Synced" or sources_of(synced.get("comparedTo", {})) != sources:
        return f"{synced.get('status', 'Unknown')}: {operation.get('message', '')[:200]}"
    own = sources_of(operation.get("operation", {}).get("sync", {})) == sources
    if own and operation.get("phase") != "Succeeded":
        return f"sync {operation.get('phase')}: {operation.get('message', '')[:200]}"
    health = status.get("health", {}).get("status")
    return "" if health == "Healthy" else f"health {health}"


def wait(env, written, timeout, on=True):
    waiting = {}
    for doc in written.values():
        for service in doc.get("services") or [{"name": PLATFORM, "tag": None, "migrateTag": None}]:
            waiting[service["name"]] = (doc["configRevision"], service["tag"], service["migrateTag"])
    reasons, end = {}, time.time() + timeout
    while waiting and time.time() < end:
        for name, (revision, tag, migrate_tag) in list(waiting.items()):
            app = application(env, name)
            reasons[name] = problem(app, revision, tag, migrate_tag, on)
            if not reasons[name]:
                del waiting[name]
                print(f"deploy: {env}-{name} is Healthy{f' with {tag}' if tag else ''}", flush=True)
                continue
            sync = running_sync(app)
            current = not reasons[name].startswith("waits")
            if sync and current and sync.get("sources") and sources_of(sync) != sources_of(app["spec"]):
                print(f"deploy: {env}-{name}: stopping the sync of an older release", flush=True)
                stop_sync(env, name)
        if waiting:
            time.sleep(2)
    for name in waiting:
        if running_sync(application(env, name)) is not None:
            stop_sync(env, name)
    return {name: reasons.get(name) or "not checked in time" for name in waiting}


def settle(env, docs, timeout, on=True):
    refresh()
    return wait(env, docs, timeout, on)


def report(env, failed):
    return "; ".join(f"{env}-{name}: {why}" for name, why in failed.items())


def stores_problem(env, doc):
    return problem(application(env, PLATFORM), doc["configRevision"], None, None)


def need_stores(env, names, timeout):
    if PLATFORM in names:
        return
    doc, on = gitea.read(lambda tree: (newest_releases(tree, env).get(PLATFORM), is_on(tree, env)))
    if doc is None:
        why = "it was never released"
    elif doc["status"] == "healthy":
        why = stores_problem(env, doc) if on else ""
    elif not on:
        why = f"its release is {doc['status']}"
    elif not stores_problem(env, doc) or not (failed := settle(env, {PLATFORM: doc}, timeout)):
        why = ""
    else:
        why = f"its release is {doc['status']}, {failed[PLATFORM]}"
    if why:
        sys.exit(f"deploy: {PLATFORM} is not healthy in {env}: {why}; release it first: deploy.py {env} {PLATFORM}")


def prepare(env, names, timeout, may_switch=True):
    stores = {}

    def change(tree):
        if not is_on(tree, env):
            if not may_switch:
                raise EnvironmentOff(env)
            turn(tree, env, True)
        stores.update({name: doc for name, doc in newest_releases(tree, env).items() if name == PLATFORM})

    switched = gitea.write(f"{env}: on", change)
    if switched:
        print(f"deploy: {env} was off and is switched on", flush=True)
    if PLATFORM in names or not switched and not stores_problem(env, stores[PLATFORM]):
        return
    if failed := settle(env, stores, timeout):
        sys.exit(f"deploy: {env} is on, but its stores are not Healthy: {report(env, failed)}; nothing was released")


def running_pods(env):
    pods = json.loads(ae.kube("-n", f"agora-{env}", "get", "pods", "-o", "json").stdout)["items"]
    return sorted(p["metadata"]["name"] for p in pods if p["status"].get("phase") not in ("Succeeded", "Failed"))


def switch(env, on, root=ae.REPO, timeout=240):
    known_environment(root, env)
    docs, word = {}, "on" if on else "off"

    def change(tree):
        docs.clear()
        docs.update(newest_releases(tree, env))
        if not on and (pending := [name for name, doc in docs.items() if doc["status"] == "pending"]):
            sys.exit(f"deploy: {env} stays on: the release of {', '.join(pending)} is pending; release it again first")
        turn(tree, env, on)

    gitea.write(f"{env}: {word}", change)
    end = time.time() + timeout
    if failed := settle(env, docs, timeout, on):
        sys.exit(f"deploy: {env} is set to {word}, but not done: {report(env, failed)}")
    while not on and (left := running_pods(env)):
        if time.time() >= end:
            sys.exit(f"deploy: {env} is set to off, but these pods still run: {', '.join(left)}")
        time.sleep(2)
    print(f"deploy: {env} is {word}", flush=True)


def with_migrations(doc, newest):
    services = [{**s, "migrateTag": newest.get(s["name"], s["migrateTag"])} for s in doc.get("services", [])]
    return {**doc, **({"services": services} if services else {})}


def restore(env, docs, bases, failed, timeout):
    missing = [name for name in docs if not bases[name]]
    if missing:
        sys.exit(f"deploy: not Healthy: {report(env, failed)}; no healthy release to restore for {', '.join(missing)}")
    ran = {s["name"]: s["migrateTag"] for d in docs.values() for s in d.get("services", [])
           if not failed.get(s["name"], "").startswith(("OutOfSync", "Unknown"))}
    old = {name: with_migrations(bases[name], ran) for name in docs}
    write_docs(env, {name: {**doc, "status": "pending"} for name, doc in old.items()}, f"restore {' '.join(old)}")
    still = settle(env, old, timeout)
    if not still:
        write_docs(env, old, f"{' '.join(old)} restored")
    end = f"NOT restored: {report(env, still)}" if still else f"{', '.join(old)} restored"
    sys.exit(f"deploy: not Healthy: {report(env, failed)}; {end}")


def deploy(env, names, root=ae.REPO, timeout=240, may_switch=True):
    known_environment(root, env)
    plan = {name: [] if name == PLATFORM else services_of(root, env, name) for name in names}
    if gitea.run(["git", "status", "--porcelain"], cwd=root).stdout:
        sys.exit("deploy: uncommitted changes; a release names the commit it was built from")
    check_settings(root, env, [s for services in plan.values() for s in services])
    need_stores(env, names, timeout)
    commit = gitea.run(["git", "rev-parse", "HEAD"], cwd=root).stdout.strip()
    bases = gitea.read(lambda tree: {name: next(healthy(history(tree, env, name)), None) for name in names})
    changed = [s for name, services in plan.items() for s in changed_services(root, env, services, bases[name])]
    print(f"deploy: changed services: {' '.join(changed) or 'none'}", flush=True)
    addresses, built = addresses_of(root, env, changed), {}
    add_secrets(root, env)
    if changed:
        test_units(root, changed)
        built = build(root, changed, commit, addresses)
    gitea.publish(root)
    prepare(env, names, timeout, may_switch)
    docs = {}

    def compose(tree):
        revision = config_revision(tree)
        for name, services in plan.items():
            doc = {"context": name, "commit": commit, "configRevision": revision, "status": "pending"}
            if name == PLATFORM:
                doc.update(yaml.safe_load((tree / "envs" / env / "stores.yaml").read_text()))
            else:
                old = {s["name"]: s for s in (bases[name] or {}).get("services", [])}
                doc["services"] = [{"name": s, **built[s]} if s in built else old[s] for s in services]
            docs[name] = doc

    gitea.read(compose)
    write_docs(env, docs, f"release {' '.join(docs)}")
    failed = settle(env, docs, timeout)
    if failed:
        restore(env, docs, bases, failed, timeout)
    write_docs(env, {name: {**doc, "status": "healthy"} for name, doc in docs.items()}, f"{' '.join(docs)} healthy")


def rollback(env, names, root=ae.REPO, timeout=240):
    need_stores(env, names, timeout)
    head = gitea.run(["git", "rev-parse", "HEAD"], cwd=root).stdout.strip()

    def find(tree):
        found = {}
        for name in names:
            docs = list(history(tree, env, name))
            found[name] = {**with_migrations(before_current(name, docs), migrations(docs[0])), "status": "pending", "rolledBackAt": head}
        return found

    docs = gitea.read(find)
    prepare(env, names, timeout)
    write_docs(env, docs, f"rollback {' '.join(docs)}")
    failed = settle(env, docs, timeout)
    if failed:
        sys.exit(f"deploy: rollback is not Healthy: {report(env, failed)}")
    write_docs(env, {name: {**doc, "status": "healthy"} for name, doc in docs.items()}, f"{' '.join(docs)} healthy")


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("env")
    parser.add_argument("context", nargs="*", help=f"a context of units.yaml, edge, an app, or {PLATFORM}")
    parser.add_argument("--rollback", action="store_true", help="return to the healthy release before the current one")
    parser.add_argument("--running", choices=("on", "off"), help="switch the environment on or off instead of releasing")
    parser.add_argument("--timeout", type=int, default=240)
    args = parser.parse_args(argv)
    if bool(args.running) == bool(args.context) or args.running and args.rollback:
        parser.error("name the contexts to release, or use --running alone")
    if not running():
        sys.exit(f"deploy: {args.env} does not run on this machine (make -C infra/cluster cluster-up)")
    if args.running:
        switch(args.env, args.running == "on", timeout=args.timeout)
        return
    (rollback if args.rollback else deploy)(args.env, args.context, timeout=args.timeout)


if __name__ == "__main__":
    main()
