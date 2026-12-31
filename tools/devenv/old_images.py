#!/usr/bin/env python3
"""Keep the image of every service that runs, one older one to go back to and the newest build; delete the other ones from the local registry and the cluster."""
import argparse
import contextlib
import fcntl
import json
import re
import subprocess
import sys
import time
import urllib.error

import agora_env as ae
import deploy
import gitea
import yaml

REGISTRY_CONTAINER = "kind-registry"
NODE = "marketplace-control-plane"
OURS = re.compile(r"([a-z0-9-]+)/agora-[a-z0-9-]+")
RUNNING = re.compile(rf"{re.escape(ae.REGISTRY)}/([a-z0-9/._-]+):([\w.-]+)")
START_SECONDS = 60


def tags(doc):
    return {s["name"]: s["tag"] for s in doc.get("services", [])}


def releases_to_keep(docs):
    healthy = list(deploy.healthy(docs))
    current, newest = docs[0], healthy[0] if healthy else docs[0]
    older = [next((d for d in healthy if deploy.content(d) != deploy.content(current)), None),
             next((d for d in healthy if tags(d) != tags(newest)), None)]
    return [d for d in (current, newest, *older) if d]


def names(env, context, service, images):
    return {(f"{env}/agora-{service}", images["tag"])}, {(f"{env}/agora-{repo}", images["migrateTag"]) for repo in (service, f"{context}-migrations")}


def kept_releases():
    def look(tree):
        return {(file.parts[-3], file.stem): releases_to_keep(docs) for file in tree.glob("envs/*/releases/*.yaml")
                if (docs := list(deploy.history(tree, file.parts[-3], file.stem)))}
    return gitea.read(look)


def kept(root=ae.REPO, releases=None):
    releases = kept_releases() if releases is None else releases
    found = {n for (env, context), docs in releases.items() for d in docs for s in d.get("services", []) for part in names(env, context, s["name"], s) for n in part}

    def look(tree):
        for file in tree.glob("*.yaml"):
            waiting = [b["commit"] for b in (next(deploy.builds(tree, file.stem), None), deploy.newest_build(root, tree, file.stem)) if b]
            for build in deploy.builds(tree, file.stem):
                for service in build["services"]:
                    of = {env: names(env, file.stem, service["name"], images) for env, images in service["images"].items()}
                    for env, parts in of.items():
                        source = of.get(deploy.PROMOTED_FROM.get(env), (set(), set()))
                        yield from (n for part, copied in zip(parts, source, strict=True) if build["commit"] in waiting or found & copied for n in part)

    return found | gitea.read(lambda tree: set(look(tree)), deploy.BUILDS)


def used():
    res = ae.kube("get", "pods,deployments,statefulsets,jobs,cronjobs", "-A", "-o", "json", check=False)
    if res.returncode != 0:
        sys.exit(f"images: the cluster does not answer, nothing was deleted: {res.stderr.strip()}")
    return set(RUNNING.findall(res.stdout))


def registry_tags():
    repos = json.load(ae.registry("_catalog?n=1000"))["repositories"]
    return {(repo, tag) for repo in repos for tag in json.load(ae.registry(f"{repo}/tags/list")).get("tags") or []}


def cluster_images():
    return json.loads(ae.run(["docker", "exec", NODE, "crictl", "images", "-o", "json"], capture=True).stdout)["images"]


def delete_tag(repo, tag):
    found = ae.registry(f"{repo}/manifests/{tag}")
    parts = [m["digest"] for m in json.load(found).get("manifests", [])]
    for digest in (found.headers["Docker-Content-Digest"], *parts):
        ae.registry(f"{repo}/manifests/{digest}", "DELETE").close()


def delete_from_cluster(ids):
    ae.run(["docker", "exec", NODE, "crictl", "rmi", *ids], check=False, capture=True)
    if left := {i["id"] for i in cluster_images()} & set(ids):
        sys.exit(f"images: the cluster kept {len(left)} old images: {' '.join(sorted(left))}")


def sweep():
    ae.run(["docker", "exec", REGISTRY_CONTAINER, "registry", "garbage-collect", "/etc/docker/registry/config.yml"], capture=True)
    ae.run(["docker", "restart", REGISTRY_CONTAINER], capture=True)
    end = time.monotonic() + START_SECONDS
    while time.monotonic() < end:
        with contextlib.suppress(OSError):
            ae.registry("")
            return
        time.sleep(1)
    sys.exit(f"images: the registry does not answer {START_SECONDS} s after its restart: docker logs {REGISTRY_CONTAINER}")


def parted(name):
    repo, _, tag = name.removeprefix(f"{ae.REGISTRY}/").rpartition(":")
    return (repo, tag) if name.startswith(f"{ae.REGISTRY}/") else None


def old_ones(root=ae.REPO):
    releases = kept_releases()
    if not any(d.get("services") for docs in releases.values() for d in docs):
        sys.exit("images: no release of a service was found, nothing was deleted")
    stay, known = kept(root, releases) | used(), {env for env, _ in releases}

    def old(image):
        ours = image and OURS.fullmatch(image[0])
        return bool(ours) and ours[1] in known and image not in stay

    in_registry = sorted(i for i in registry_tags() if old(i))
    in_cluster = [i for i in cluster_images() if i.get("repoTags") and all(old(parted(n)) for n in i["repoTags"])]
    return in_registry, in_cluster


def delete(in_registry, in_cluster):
    if in_registry:
        try:
            for image in in_registry:
                try:
                    delete_tag(*image)
                except urllib.error.HTTPError as e:
                    if e.code != 404:
                        raise
        finally:
            sweep()
    if in_cluster:
        delete_from_cluster([i["id"] for i in in_cluster])


def clean(preview=False):
    if not deploy.running():
        print("images: the cluster does not run on this machine; nothing was deleted")
        return
    try:
        with ae.images_lock(fcntl.LOCK_EX | fcntl.LOCK_NB):
            in_registry, in_cluster = old_ones()
            if preview:
                print("\n".join(f"{repo}:{tag}" for repo, tag in in_registry))
            else:
                delete(in_registry, in_cluster)
            print(f"images: {'would delete' if preview else 'deleted'} {len(in_registry)} old images from the registry and {len(in_cluster)} from the cluster")
    except BlockingIOError:
        print("images: a build or a release runs; the next release cleans")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=["show", "clean"], help="show lists what clean would delete")
    try:
        clean(parser.parse_args().command == "show")
    except (subprocess.SubprocessError, urllib.error.URLError, yaml.YAMLError) as e:
        sys.exit(f"images: {e}")
