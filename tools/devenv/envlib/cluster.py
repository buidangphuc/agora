import contextlib
import fcntl
import sys
import urllib.error
import urllib.request
from pathlib import Path

from envlib import builds, core

REGISTRY = "localhost:5001"
IMAGES_LOCK = Path.home() / ".cache/agora-env/images.lock"
MANIFESTS = ", ".join(f"application/vnd.{kind}+json" for kind in (
    "oci.image.manifest.v1", "docker.distribution.manifest.v2", "oci.image.index.v1", "docker.distribution.manifest.list.v2"))


def kube(*args, check=True, capture=True):
    return core.run(["kubectl", "--context", "kind-marketplace", *args], check=check, capture=capture)


def push_image(ref, repo):
    iid = builds.image_id(ref)
    if not iid:
        sys.exit(f"agora-env: image {ref} not found")
    tag = f"sha-{iid.split(':')[-1][:12]}"
    target = f"{REGISTRY}/{repo}:{tag}"
    core.run(["docker", "tag", ref, target])
    core.run(["docker", "push", "-q", target], capture=True)
    core.run(["docker", "rmi", target], check=False, capture=True)
    return tag


@contextlib.contextmanager
def images_lock(how=fcntl.LOCK_SH):
    IMAGES_LOCK.parent.mkdir(parents=True, exist_ok=True)
    with IMAGES_LOCK.open("a") as file:
        fcntl.flock(file, how)
        yield


def registry(path, method="GET"):
    request = urllib.request.Request(f"http://{REGISTRY}/v2/{path}", method=method, headers={"Accept": MANIFESTS})
    return urllib.request.urlopen(request, timeout=30)


def image_exists(repo, tag):
    try:
        registry(f"{repo}/manifests/{tag}", "HEAD").close()
    except urllib.error.HTTPError as e:
        if e.code == 404:
            return False
        raise
    return True
