#!/usr/bin/env python3
"""Release contexts to an environment (plans/context-deploy): take the green build of the CI, write release files, wait for ArgoCD. A release to dev is followed by its e2e. Staging gets what is healthy in dev and counts it as healthy after its e2e. Or switch an environment on and off."""
import argparse
import itertools
import json
import re
import signal
import subprocess
import sys
import tarfile
import tempfile
import time
import urllib.error
from pathlib import Path

import yaml

import agora_env as ae
import compat
import gitea
import release_e2e
import required_settings

PLATFORM = "platform"
BUILDS = "builds"
PROMOTED_FROM = {"staging": "dev"}
MIGRATION_SECONDS = 600
LAST_LOOK_SECONDS = 10
REFUSED_AS_DIRTY = "Dirty database version"
MIGRATION_QUERY = "SELECT version, dirty FROM public.schema_migrations"
OWNER_DECIDES = "nothing repairs a dirty database, the owner decides: docs/runbooks/failed-migration.md"
NOT_CODE = re.compile(r"(^|/)(README|AGENTS|CLAUDE|CHANGELOG)\.md$|(^|/)docs/.*\.md$|(^|/)(ci|FEATURES)\.yaml$"
                      r"|^contracts/buf\.yaml$|(^|/)testdata/|_test\.(go|sh)$|\.test\.tsx?$")
ONLY_IN_GITEA = [":(exclude,glob)envs/*/releases/**", ":(exclude,glob)envs/*/state.yaml"]


class NotBuilt(SystemExit):
    pass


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


def environments(root):
    return sorted(p.parent.name for p in (root / "infra/gitops/envs").glob("*/stores.yaml"))


def environments_of(root, service):
    return [env for env in environments(root) if (root / settings_file(env, service)).exists()]


def switched_off(root):
    return gitea.read(lambda tree: [env for env in environments(root) if env in PROMOTED_FROM and not is_on(tree, env)])


def image_environments(root, service, off):
    web = ae.unit_map(root).by_name(service).kind == "web"
    return [env for env in environments_of(root, service) if not (web and env in off)]


def known_environment(root, env):
    if not (root / "infra/gitops/envs" / env / "stores.yaml").exists():
        sys.exit(f"deploy: unknown environment {env}")


def known_contexts(root, names):
    known = {PLATFORM, *releases(root)}
    if unknown := [name for name in names if name not in known]:
        sys.exit(f"deploy: unknown context {', '.join(unknown)} (known: {', '.join(sorted(known))})")


def services_of(root, env, name, hint=""):
    found = sorted(s for s in releases(root).get(name, []) if (root / settings_file(env, s)).exists())
    if not found:
        sys.exit(f"deploy: {name} has no settings in envs/{env}/services{hint}")
    return found


def check_settings(root, env, services, hint=""):
    units, found = ae.unit_map(root), []
    for service in services:
        unit = units.by_name(service)
        if unit.kind == "go" and (keys := required_settings.missing(root, unit.path, env, service)):
            found.append(f"{service} needs {', '.join(keys)}")
    if found:
        sys.exit(f"deploy: settings are missing in {env}: {'; '.join(found)}; set a value under env in {settings_file(env, '<service>')}, "
                 f"or name a secret in secrets.keys of the service and set secrets.enabled{hint}")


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


def versions(tree, path):
    for commit in gitea.run(["git", "log", "--format=%H", "--", path], check=False, cwd=tree).stdout.split():
        shown = gitea.run(["git", "show", f"{commit}:{path}"], check=False, cwd=tree)
        if shown.returncode != 0:
            return
        yield yaml.safe_load(shown.stdout)


def history(tree, env, name):
    return versions(tree, f"envs/{env}/releases/{name}.yaml")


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


def write_docs(env, docs, message, gone=(), expected=None):
    def change(tree):
        found = newest_releases(tree, env)
        if moved := [name for name, doc in (expected or {}).items() if found.get(name) != doc]:
            sys.exit(f"deploy: the release of {', '.join(moved)} in {env} was changed by somebody else during the e2e; nothing was written")
        if any(doc["status"] == "pending" for doc in docs.values()) and not is_on(tree, env):
            raise EnvironmentOff(env)
        folder = tree / "envs" / env / "releases"
        folder.mkdir(parents=True, exist_ok=True)
        for name, doc in docs.items():
            (folder / f"{name}.yaml").write_text(yaml.safe_dump(doc, sort_keys=False, width=1000))
        for name in gone:
            (folder / f"{name}.yaml").unlink(missing_ok=True)

    gitea.write(f"{env}: {message}", change)


def changed_services(root, services, base):
    if not base or not base.get("commit"):
        return list(services)
    diff = gitea.run(["git", "diff", "--name-only", "--no-renames", base["commit"], "HEAD"], check=False, cwd=root)
    if diff.returncode != 0:
        return list(services)
    units, files = ae.unit_map(root), diff.stdout.splitlines()
    touched = {u.name or u.id for u in units.affected([f for f in files if not NOT_CODE.search(f)])}
    touched |= {s for s in services if units.by_name(s).kind == "web" and any(settings_file(env, s) in files for env in environments(root))}
    released = {s["name"] for s in base.get("services", [])}
    return [s for s in services if s in touched or s not in released]


def ancestor(root, old, new):
    return gitea.run(["git", "merge-base", "--is-ancestor", old, new], check=False, cwd=root).returncode == 0


def builds(tree, name):
    return versions(tree, f"{name}.yaml")


def newest_build(root, tree, name):
    return next((doc for doc in builds(tree, name) if ancestor(root, doc["commit"], "HEAD")), None)


def unbuilt(root, services, doc, off):
    whole = [s for s in (doc or {}).get("services", []) if set(image_environments(root, s["name"], off)) <= set(s["images"])]
    return changed_services(root, services, {"commit": (doc or {}).get("commit"), "services": whole})


def green(root, env, plan):
    docs, off = gitea.read(lambda tree: {name: newest_build(root, tree, name) for name in plan}, BUILDS), switched_off(root)
    if missing := [f"{name} ({' '.join(found)})" for name, services in plan.items() if (found := unbuilt(root, services, docs[name], off))]:
        raise NotBuilt(f"deploy: nothing was released to {env}: the CI has no green build of {', '.join(missing)} for this commit; "
                       "wait for the workflow ci, or look at why its last run is red")
    return {s["name"]: s["images"][env] for doc in docs.values() for s in doc["services"] if env in s["images"]}


def add_secrets(root, env):
    if subprocess.call(["bash", str(root / "infra/cluster/env-secrets.sh"), env]) != 0:
        sys.exit(f"deploy: the secrets of {env} are not complete")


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


def migrating(env, service):
    res = ae.kube("-n", f"agora-{env}", "get", "job", f"{service}-migrate", "-o", "json", check=False)
    if res.returncode != 0 or not json.loads(res.stdout).get("status", {}).get("active"):
        return False
    return REFUSED_AS_DIRTY not in ae.kube("-n", f"agora-{env}", "logs", f"job/{service}-migrate", "--all-pods", "--tail=5", check=False).stdout


def migration_state(env, database):
    res = ae.kube("-n", f"agora-{env}", "exec", "deploy/postgres", "--pod-running-timeout=10s", "--",
                  "psql", "-U", "postgres", "-d", database, "-Atc", MIGRATION_QUERY, check=False)
    row = re.fullmatch(r"(?:(-?\d+)\|([tf]))?", res.stdout.strip())
    return (row[1] or "", row[2] == "t") if res.returncode == 0 and row else ("", None)


def migration_states(root, env, services):
    units = {service: ae.unit_map(root).by_name(service) for service in services}
    return {service: (unit.db, *migration_state(env, unit.db)) for service, unit in units.items() if unit and unit.db}


def failed_migration(service, database, version):
    return f"migration of {service} failed: database {database} is dirty at version {version}"


def look_at_databases(root, env, services):
    dirty, busy, unknown = {}, [], []
    states = migration_states(root, env, services)
    for service, (db, version, is_dirty) in states.items():
        if is_dirty and migrating(env, service):
            busy.append(f"the migration of {service} to version {version} still runs in {db}, wait for it")
            continue
        if is_dirty:
            version, is_dirty = migration_state(env, db)
        if is_dirty is None:
            unknown.append(db)
        elif is_dirty:
            dirty[service] = f"{failed_migration(service, db, version)}; {OWNER_DECIDES}"
    return dirty, busy, unknown, len(unknown) < len(states)


def findings(dirty, busy, unknown):
    return [*busy, *dirty.values(), *(f"the version of {db} is not known, because Postgres gave no answer" for db in unknown)]


def need_clean(root, env, services, new_stores):
    dirty, busy, unknown, _ = look_at_databases(root, env, services)
    if found := [*busy, *dirty.values()]:
        sys.exit(f"deploy: nothing was released to {env}: {'; '.join(found)}")
    if unknown and not new_stores:
        sys.exit(f"deploy: nothing was released to {env}: the version of {', '.join(unknown)} is not known, because Postgres gave no answer")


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
    last = end + MIGRATION_SECONDS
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
        if end <= time.time() < last and (busy := [name for name in waiting if migrating(env, name)]):
            print(f"deploy: the migration of {', '.join(busy)} still runs, waiting longer", flush=True)
            end = time.time() + timeout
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
    doc, on = gitea.read(lambda tree: (newest_releases(tree, env).get(PLATFORM), is_on(tree, env)))
    if PLATFORM in names:
        why = ""
    elif doc is None:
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
    return on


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


def warn_before_off(root, env, services):
    dirty, busy, unknown, _ = look_at_databases(root, env, services)
    found = findings(dirty, busy, unknown)
    if dirty:
        found.append(f"after --running on {', '.join(dirty)} will not come back until that is decided")
    if found:
        print(f"deploy: warning: {'; '.join(found)}", flush=True)


def dirty_after_on(root, env, services, end):
    seen = False
    while True:
        dirty, busy, unknown, answered = look_at_databases(root, env, services)
        if not busy and (not unknown or seen) or time.time() >= end:
            return dirty
        seen = answered
        time.sleep(2)


def switch(env, on, root=ae.REPO, timeout=240):
    known_environment(root, env)
    docs, word = {}, "on" if on else "off"
    was_on, released = gitea.read(lambda tree: (is_on(tree, env), newest_releases(tree, env)))
    services = [s["name"] for doc in released.values() for s in doc.get("services", [])]
    if was_on and not on:
        warn_before_off(root, env, services)

    def change(tree):
        docs.clear()
        docs.update(newest_releases(tree, env))
        if not on and (pending := [name for name, doc in docs.items() if doc["status"] == "pending"]):
            sys.exit(f"deploy: {env} stays on: the release of {', '.join(pending)} is pending; release it again first")
        turn(tree, env, on)

    gitea.write(f"{env}: {word}", change)
    end = time.time() + timeout
    if on:
        refresh()
        if dirty := dirty_after_on(root, env, services, end):
            sys.exit(f"deploy: {env} is set to on, but {', '.join(dirty)} do{'es' if len(dirty) == 1 else ''} not come back: {'; '.join(dirty.values())}; "
                     "ArgoCD starts the others, look with: make -C infra/cluster status")
    if failed := settle(env, docs, max(end - time.time(), LAST_LOOK_SECONDS), on):
        found = findings(*look_at_databases(root, env, failed)[:3]) if on else []
        sys.exit(f"deploy: {env} is set to {word}, but not done: {'; '.join([report(env, failed), *found])}")
    while not on and (left := running_pods(env)):
        if time.time() >= end:
            sys.exit(f"deploy: {env} is set to off, but these pods still run: {', '.join(left)}")
        time.sleep(2)
    print(f"deploy: {env} is {word}", flush=True)


def with_migrations(doc, newest):
    services = [{**s, "migrateTag": newest.get(s["name"], s["migrateTag"])} for s in doc.get("services", [])]
    return {**doc, **({"services": services} if services else {})}


def restore(env, docs, bases, failed, dirty, why, timeout, expected=None):
    missing = [name for name in docs if not bases[name]]
    if PLATFORM in missing or len(missing) == len(docs):
        sys.exit(f"deploy: {why}; no healthy release to restore for {', '.join(missing)}")
    ran = {s["name"]: s["migrateTag"] for d in docs.values() for s in d.get("services", [])
           if s["name"] not in dirty and not failed.get(s["name"], "").startswith(("OutOfSync", "Unknown"))}
    old = {name: with_migrations(bases[name], ran) for name in docs if name not in missing}
    write_docs(env, {name: {**doc, "status": "pending"} for name, doc in old.items()}, f"restore {' '.join(old)}", missing, expected)
    still = settle(env, old, timeout)
    if not still:
        write_docs(env, old, f"{' '.join(old)} restored")
    end = f"NOT restored: {report(env, still)}" if still else f"{', '.join(old)} restored"
    if missing:
        end += f"; {', '.join(missing)} removed, because it was never healthy in {env}"
    sys.exit(f"deploy: {why}; {end}")


def go_back(env, docs, bases, red, timeout):
    why = f"the e2e in {env} is red: {red}"
    if all(bases[name] and content(bases[name]) == content(doc) for name, doc in docs.items()):
        sys.exit(f"deploy: {why}; {', '.join(docs)} did not change, so there is nothing to go back to and the release stays pending; "
                 f"look at {env} itself, then release again")
    if not any(bases.values()):
        write_docs(env, {}, f"remove {' '.join(docs)}", list(docs), docs)
        sys.exit(f"deploy: {why}; {', '.join(docs)} removed, because it was never healthy in {env}")
    restore(env, docs, bases, {}, [], why, timeout, docs)


def red_e2e(root, env, docs, stop_if=None):
    try:
        running = {s["name"] for doc in gitea.read(lambda tree: newest_releases(tree, env)).values() for s in doc.get("services", [])}
        return release_e2e.check(root, env, docs, running, stop_if)
    except release_e2e.Stopped:
        raise
    except (Exception, SystemExit) as error:
        return release_e2e.CouldNotRun(f"it could not run: {error!r}")


def red_after_release(root, env, docs, stop_if=None):
    tested = {name: doc for name, doc in docs.items() if name != PLATFORM}
    if tested and (red := red_e2e(root, env, tested, stop_if)):
        text = f"the e2e in {env} is red: {red}; the release of {', '.join(tested)} stays in {env}, fix it forward with a new release"
        return release_e2e.CouldNotRun(text) if isinstance(red, release_e2e.CouldNotRun) else text
    return ""


def finish(root, env, docs, message, timeout, bases=None, e2e=False):
    write_docs(env, docs, message)
    if not (failed := settle(env, docs, timeout)):
        if e2e and (red := red_e2e(root, env, docs)):
            go_back(env, docs, bases, red, timeout)
        write_docs(env, {name: {**doc, "status": "healthy"} for name, doc in docs.items()}, f"{' '.join(docs)} healthy", expected=docs if e2e else None)
        return
    states = migration_states(root, env, failed)
    dirty = [service for service, (_, _, is_dirty) in states.items() if is_dirty]
    found = [failed_migration(s, *states[s][:2]) for s in dirty] + ([OWNER_DECIDES] if dirty else [])
    found += [f"the version of {db} is not known" for db, _, is_dirty in states.values() if is_dirty is None]
    why = f"not Healthy: {'; '.join([report(env, failed), *found])}"
    if bases is None:
        sys.exit(f"deploy: rollback is {why}")
    restore(env, docs, bases, failed, dirty, why, timeout)


def need_contracts(root, env, docs, option=""):
    moved = {name: doc["commit"] for name, doc in docs.items() if name != PLATFORM}
    if env not in PROMOTED_FROM or not moved:
        return
    there = gitea.read(lambda tree: newest_releases(tree, env))
    if pending := [name for name, doc in there.items() if doc["status"] == "pending" and name not in moved and name != PLATFORM]:
        sys.exit(f"deploy: nothing was released to {env}: the release of {', '.join(pending)} is pending in {env}, so nobody knows which contracts stay; "
                 f"name it in the same call: deploy.py {env} {' '.join([*moved, *pending])}{option}")
    after = {**there, **docs}
    running = {name: doc["commit"] for name, doc in after.items() if name != PLATFORM and name not in moved}
    services = {s["name"] for doc in after.values() for s in doc.get("services", [])}
    found = compat.refusals(root, ae.unit_map(root), services, moved, running)
    if not found:
        return
    if more := sorted({r.add for r in found if r.add}):
        advice = f"name them in one call: deploy.py {env} {' '.join([*moved, *more])}{option}"
    else:
        source = PROMOTED_FROM[env]
        advice = f"release them in {source} in one call first: deploy.py {source} {' '.join(moved)}"
    sys.exit(f"deploy: nothing was released to {env}, the contracts do not fit: {'; '.join(map(str, found))}; {advice}")


def tree_of(root, commit, folder):
    packed, tree = folder / f"{commit}.tar", folder / commit
    if gitea.run(["git", "archive", "-o", packed, commit], check=False, cwd=root).returncode != 0:
        sys.exit(f"deploy: commit {commit[:12]} is not in this checkout; fetch it first")
    with tarfile.open(packed) as archive:
        archive.extractall(tree, filter="data")
    return tree


def newest_healthy(tree, env, name):
    docs = list(history(tree, env, name))
    found = next(healthy(docs), None)
    newer = itertools.takewhile(lambda doc: doc["status"] != "healthy", docs)
    return found, bool(found) and any(doc.get("rolledBackAt") and content(doc) != content(found) for doc in newer)


def next_step(env, name, doc):
    source = PROMOTED_FROM[env]
    return f"; this was read at {doc['commit'][:12]}, the commit that runs in {source}: after the change is on main run deploy.py {source} {name}, then promote again"


def same_build(root, env, name, doc, released, docs):
    source, found = PROMOTED_FROM[env], {}
    before = [d for d in docs if ancestor(root, d["commit"], doc["commit"])]
    for key, where in (("tag", before), ("migrateTag", docs)):
        images = (s["images"] for d in where for s in d["services"] if s["name"] == released["name"])
        found[key] = next((i[env][key] for i in images if env in i and i.get(source, {}).get(key) == released[key]), None)
    if None in found.values():
        sys.exit(f"deploy: nothing was promoted: the CI kept no image of {released['name']} for {env} from the build that runs in {source}; "
                 f"release it there again first: deploy.py {source} {name}; a web app gets its image for {env} only while {env} is on, "
                 f"so switch it on and run the workflow ci before")
    return {"name": released["name"], **found}


def copy_of(root, tree, env, name, doc, docs):
    services, released = services_of(tree, env, name, next_step(env, name, doc)), {s["name"]: s for s in doc["services"]}
    if missing := [s for s in services if s not in released]:
        sys.exit(f"deploy: {', '.join(missing)} of {name} has settings in {env}, but does not run in {PROMOTED_FROM[env]}")
    return {"context": name, "commit": doc["commit"], "configRevision": doc["configRevision"], "status": "pending",
            "services": [same_build(root, env, name, doc, released[s], docs) for s in services]}


def promote(env, names, root=ae.REPO, timeout=240):
    source = PROMOTED_FROM[env]
    if PLATFORM in names:
        sys.exit(f"deploy: {PLATFORM} of {env} is released from main and alone: deploy.py {env} {PLATFORM}")
    newest, bases = gitea.read(lambda tree: ({name: newest_healthy(tree, source, name) for name in names},
                                             {name: next(healthy(history(tree, env, name)), None) for name in names}))
    if left := [name for name, (_, rolled_away) in newest.items() if rolled_away]:
        sys.exit(f"deploy: nothing was promoted: the rollback of {', '.join(left)} in {source} did not get healthy, and the newest healthy release is the one "
                 f"it left; release a good version there first: deploy.py {source} {' '.join(left)}")
    found = {name: doc for name, (doc, _) in newest.items()}
    if missing := [name for name, doc in found.items() if not doc]:
        sys.exit(f"deploy: no healthy release of {', '.join(missing)} in {source}; nothing was promoted")
    with tempfile.TemporaryDirectory() as folder:
        trees = {commit: tree_of(root, commit, Path(folder)) for commit in dict.fromkeys(doc["commit"] for doc in found.values())}
        built = gitea.read(lambda tree: {name: list(builds(tree, name)) for name in names}, BUILDS)
        docs = {name: copy_of(root, trees[doc["commit"]], env, name, doc, built[name]) for name, doc in found.items()}
        for name, doc in docs.items():
            check_settings(trees[doc["commit"]], env, [s["name"] for s in doc["services"]], next_step(env, name, doc))
        need_images(env, docs)
        need_contracts(root, env, docs)
        services = [s["name"] for doc in docs.values() for s in doc["services"]]
        on = need_stores(env, names, timeout)
        if on:
            need_clean(root, env, services, False)
        for tree in trees.values():
            add_secrets(tree, env)
    for name, doc in docs.items():
        print(f"deploy: promoting {name} of {source} at {doc['commit'][:12]}", flush=True)
    prepare(env, names, timeout)
    if not on:
        need_clean(root, env, services, False)
    finish(root, env, docs, f"promote {' '.join(docs)}", timeout, bases, e2e=True)


def need_images(env, docs):
    try:
        for name, doc in docs.items():
            for service in doc.get("services", []):
                own, migration = f"{env}/agora-{service['name']}", f"{env}/agora-{name}-migrations"
                for repos, tag in (((own,), service["tag"]), ((own, migration), service["migrateTag"])):
                    if not any(ae.image_exists(repo, tag) for repo in repos):
                        sys.exit(f"deploy: {repos[-1]}:{tag} is not in the registry, which keeps the running image, one older one and the newest build; nothing was released. "
                                 "Release the newest build, or revert the change on main: the CI builds and releases it")
    except urllib.error.URLError as e:
        print(f"deploy: warning: the registry does not answer ({e}), so nobody looked whether the images are there", flush=True)


def deploy(env, names, root=ae.REPO, timeout=240, may_switch=True, e2e=True):
    known_environment(root, env)
    known_contexts(root, names)
    if env in PROMOTED_FROM and names != [PLATFORM]:
        promote(env, names, root, timeout)
        return
    plan = {name: [] if name == PLATFORM else services_of(root, env, name) for name in names}
    services = [s for found in plan.values() for s in found]
    if gitea.run(["git", "status", "--porcelain"], cwd=root).stdout:
        sys.exit("deploy: uncommitted changes; a release names the commit it was built from")
    check_settings(root, env, services)
    on = need_stores(env, names, timeout)
    if on:
        need_clean(root, env, services, PLATFORM in names)
    commit = gitea.run(["git", "rev-parse", "HEAD"], cwd=root).stdout.strip()
    bases = gitea.read(lambda tree: {name: next(healthy(history(tree, env, name)), None) for name in names})
    built = green(root, env, {name: found for name, found in plan.items() if found})
    need_images(env, {name: {"services": [{"name": s, **built[s]} for s in found]} for name, found in plan.items()})
    add_secrets(root, env)
    gitea.publish(root)
    prepare(env, names, timeout, may_switch)
    if not on:
        need_clean(root, env, services, PLATFORM in names)
    docs = {}

    def compose(tree):
        revision = config_revision(tree)
        for name, found in plan.items():
            doc = {"context": name, "commit": commit, "configRevision": revision, "status": "pending"}
            if name == PLATFORM:
                doc.update(yaml.safe_load((tree / "envs" / env / "stores.yaml").read_text()))
            else:
                doc["services"] = [{"name": s, **built[s]} for s in found]
            docs[name] = doc

    gitea.read(compose)
    finish(root, env, docs, f"release {' '.join(docs)}", timeout, bases)
    if e2e and (red := red_after_release(root, env, docs)):
        sys.exit(f"deploy: {red}")
    return docs


def rollback(env, names, root=ae.REPO, timeout=240):
    known_contexts(root, names)
    on = need_stores(env, names, timeout)
    head = gitea.run(["git", "rev-parse", "HEAD"], cwd=root).stdout.strip()

    def find(tree):
        found = {}
        for name in names:
            docs = list(history(tree, env, name))
            found[name] = {**with_migrations(before_current(name, docs), migrations(docs[0])), "status": "pending", "rolledBackAt": head}
        return found

    docs = gitea.read(find)
    services = [s["name"] for doc in docs.values() for s in doc.get("services", [])]
    need_images(env, docs)
    need_contracts(root, env, docs, " --rollback")
    if on:
        need_clean(root, env, services, PLATFORM in names)
    prepare(env, names, timeout)
    if not on:
        need_clean(root, env, services, PLATFORM in names)
    finish(root, env, docs, f"rollback {' '.join(docs)}", timeout)


def stopped(number, frame):
    raise KeyboardInterrupt(f"signal {number}")


def main(argv=None):
    signal.signal(signal.SIGTERM, stopped)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("env")
    parser.add_argument("context", nargs="*", help=f"a context of units.yaml, edge, an app, or {PLATFORM}")
    parser.add_argument("--further", default="", help="more contexts for the same call, in one text with spaces or commas between them")
    parser.add_argument("--rollback", action="store_true", help="return to the healthy release before the current one")
    parser.add_argument("--running", choices=("on", "off"), help="switch the environment on or off instead of releasing")
    parser.add_argument("--timeout", type=int, default=240)
    args = parser.parse_args(argv)
    names = list(dict.fromkeys([*args.context, *re.split(r"[\s,]+", args.further.strip(" ,"))])) if args.further.strip(" ,") else args.context
    if bool(args.running) == bool(names) or args.running and args.rollback:
        parser.error("name the contexts to release, or use --running alone")
    known_contexts(ae.REPO, names)
    if not running():
        sys.exit(f"deploy: {args.env} does not run on this machine (make -C infra/cluster cluster-up)")
    if args.running:
        switch(args.env, args.running == "on", timeout=args.timeout)
        return
    with ae.images_lock():
        (rollback if args.rollback else deploy)(args.env, names, timeout=args.timeout)


if __name__ == "__main__":
    main()
