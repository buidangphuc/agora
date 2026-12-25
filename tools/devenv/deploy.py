#!/usr/bin/env python3
"""Release contexts to an environment (plans/context-deploy): test and build what changed, write release files, wait for ArgoCD."""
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

PLATFORM = "platform"
RELEASED = ("go", "web")
ADDRESS = re.compile(r"(?m)^ARG (NEXT_PUBLIC_\w+)")
NOT_CODE = re.compile(r"(^|/)(README|AGENTS|CLAUDE|CHANGELOG)\.md$|(^|/)docs/.*\.md$|(^|/)ci\.yaml$")
ONLY_IN_GITEA = [":(exclude,glob)envs/*/releases/**", ":(exclude,glob)envs/e2e/initiatives/**"]


def releases(root):
    units, found = ae.unit_map(root), {}
    for unit in units.of_kind("go", "python", "web"):
        found.setdefault(units.context(unit) or ("edge" if unit.id == "gateway" else unit.id), []).append(unit.name or unit.id)
    return found


def settings_file(env, service):
    return f"infra/gitops/envs/{env}/services/{service}.yaml"


def services_of(root, env, name):
    known = releases(root)
    if name not in known:
        sys.exit(f"deploy: unknown context {name} (known: {', '.join(sorted(known))})")
    found = sorted(s for s in known[name] if (root / settings_file(env, s)).exists())
    if not found:
        sys.exit(f"deploy: {name} has no settings in envs/{env}/services")
    return found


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


def problem(app, revision, tag, migrate_tag):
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
    operation, synced = status.get("operationState", {}), status.get("sync", {})
    if synced.get("status") != "Synced" or sources_of(synced.get("comparedTo", {})) != sources:
        return f"{synced.get('status', 'Unknown')}: {operation.get('message', '')[:200]}"
    own = sources_of(operation.get("operation", {}).get("sync", {})) == sources
    if own and operation.get("phase") != "Succeeded":
        return f"sync {operation.get('phase')}: {operation.get('message', '')[:200]}"
    health = status.get("health", {}).get("status")
    return "" if health == "Healthy" else f"health {health}"


def wait(env, written, timeout):
    waiting = {}
    for doc in written.values():
        for service in doc.get("services") or [{"name": PLATFORM, "tag": None, "migrateTag": None}]:
            waiting[service["name"]] = (doc["configRevision"], service["tag"], service["migrateTag"])
    reasons, end = {}, time.time() + timeout
    while waiting and time.time() < end:
        for name, (revision, tag, migrate_tag) in list(waiting.items()):
            app = application(env, name)
            reasons[name] = problem(app, revision, tag, migrate_tag)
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


def settle(env, docs, timeout):
    refresh()
    return wait(env, docs, timeout)


def report(env, failed):
    return "; ".join(f"{env}-{name}: {why}" for name, why in failed.items())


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
    write_docs(env, old, f"restore {' '.join(old)}")
    still = settle(env, old, timeout)
    end = f"NOT restored: {report(env, still)}" if still else f"{', '.join(old)} restored"
    sys.exit(f"deploy: not Healthy: {report(env, failed)}; {end}")


def deploy(env, names, root=ae.REPO, timeout=240):
    if not (root / "infra/gitops/envs" / env / "stores.yaml").exists():
        sys.exit(f"deploy: unknown environment {env}")
    plan = {name: [] if name == PLATFORM else services_of(root, env, name) for name in names}
    if gitea.run(["git", "status", "--porcelain"], cwd=root).stdout:
        sys.exit("deploy: uncommitted changes; a release names the commit it was built from")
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
    head = gitea.run(["git", "rev-parse", "HEAD"], cwd=root).stdout.strip()

    def find(tree):
        found = {}
        for name in names:
            docs = list(history(tree, env, name))
            found[name] = {**with_migrations(before_current(name, docs), migrations(docs[0])), "status": "pending", "rolledBackAt": head}
        return found

    docs = gitea.read(find)
    write_docs(env, docs, f"rollback {' '.join(docs)}")
    failed = settle(env, docs, timeout)
    if failed:
        sys.exit(f"deploy: rollback is not Healthy: {report(env, failed)}")
    write_docs(env, {name: {**doc, "status": "healthy"} for name, doc in docs.items()}, f"{' '.join(docs)} healthy")


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("env")
    parser.add_argument("context", nargs="+", help=f"a context of units.yaml, edge, an app, or {PLATFORM}")
    parser.add_argument("--rollback", action="store_true", help="return to the healthy release before the current one")
    parser.add_argument("--timeout", type=int, default=240)
    args = parser.parse_args(argv)
    if not running():
        sys.exit(f"deploy: {args.env} does not run on this machine (make -C infra/cluster cluster-up)")
    (rollback if args.rollback else deploy)(args.env, args.context, timeout=args.timeout)


if __name__ == "__main__":
    main()
