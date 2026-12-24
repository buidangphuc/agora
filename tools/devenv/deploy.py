#!/usr/bin/env python3
"""Release contexts to an environment (plans/context-deploy): push images, write release files, wait for ArgoCD."""
import argparse
import json
import sys
import time

import yaml

import agora_env as ae
import gitea

PLATFORM = "platform"
ONLY_IN_GITEA = [":(exclude,glob)envs/*/releases/**", ":(exclude,glob)envs/e2e/initiatives/**"]


def releases(root):
    units, found = ae.unit_map(root), {}
    for unit in units.of_kind("go", "ai", "frontend"):
        found.setdefault(units.context(unit) or ("edge" if unit.id == "gateway" else unit.id), []).append(unit.name or unit.id)
    return found


def services_of(root, env, name):
    known = releases(root)
    if name not in known:
        sys.exit(f"deploy: unknown context {name} (known: {', '.join(sorted(known))})")
    settings = root / "infra/gitops/envs" / env / "services"
    found = sorted(s for s in known[name] if (settings / f"{s}.yaml").exists())
    if not found:
        sys.exit(f"deploy: {name} has no settings in envs/{env}/services")
    return found


def config_revision(tree):
    return gitea.run(["git", "log", "-1", "--format=%H", "--", ".", *ONLY_IN_GITEA], cwd=tree).stdout.strip()


def write_releases(env, tags):
    written = {}

    def change(tree):
        revision, folder = config_revision(tree), tree / "envs" / env / "releases"
        folder.mkdir(parents=True, exist_ok=True)
        for name, services in tags.items():
            doc = {"context": name, "configRevision": revision}
            if name == PLATFORM:
                doc.update(yaml.safe_load((tree / "envs" / env / "stores.yaml").read_text()))
            else:
                doc["services"] = [{"name": s, "tag": t} for s, t in services.items()]
            written[name] = doc
            (folder / f"{name}.yaml").write_text(yaml.safe_dump(doc, sort_keys=False, width=1000))

    gitea.write(f"{env}: release {' '.join(tags)}", change)
    return written


def refresh(env):
    for name in (f"{env}-platform", f"{env}-services"):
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


def problem(app, revision, tag):
    if app is None:
        return "no Application yet"
    sources, status = sources_of(app["spec"]), app.get("status", {})
    if any(s["targetRevision"] != revision for s in sources):
        return "waits for the new settings"
    if tag and not any(p["value"] == tag for s in sources for p in s.get("helm", {}).get("parameters", [])):
        return "waits for the new image"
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
        for service in doc.get("services") or [{"name": PLATFORM, "tag": None}]:
            waiting[service["name"]] = (doc["configRevision"], service["tag"])
    reasons, end = {}, time.time() + timeout
    while waiting and time.time() < end:
        for name, (revision, tag) in list(waiting.items()):
            app = application(env, name)
            reasons[name] = problem(app, revision, tag)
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
    if waiting:
        sys.exit("deploy: not Healthy: " + "; ".join(f"{env}-{name}: {reasons.get(name)}" for name in waiting))


def deploy(env, names, root=ae.REPO, timeout=240):
    if not (root / "infra/gitops/envs" / env / "stores.yaml").exists():
        sys.exit(f"deploy: unknown environment {env}")
    plan = {name: [] if name == PLATFORM else services_of(root, env, name) for name in names}
    gitea.publish(root)
    tags = {name: {s: ae.push_image(f"agora-{s}:{ae.MAIN_TAG}", f"agora-{s}") for s in services} for name, services in plan.items()}
    written = write_releases(env, tags)
    refresh(env)
    wait(env, written, timeout)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("env")
    parser.add_argument("context", nargs="+", help=f"a context of units.yaml, edge, an app, or {PLATFORM}")
    parser.add_argument("--timeout", type=int, default=240)
    args = parser.parse_args()
    deploy(args.env, args.context, timeout=args.timeout)
