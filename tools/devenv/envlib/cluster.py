import sys

from envlib import builds, core

REGISTRY = "localhost:5001"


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
