import json
import re
import shutil
import sys
import time
from pathlib import Path

import yaml

import gitea
from envlib import builds, core

REGISTRY = "localhost:5001"
INFRA_FILES = {
    "postgres": "postgres/postgres.yaml", "redpanda": "infra/redpanda.yaml", "redis": "infra/valkey.yaml",
    "flipt": "infra/flipt.yaml", "opensearch": "infra/opensearch.yaml", "qdrant": "infra/qdrant.yaml", "minio": "infra/minio.yaml",
}
K8S_HOST = {"redis": "valkey"}


def preview_hosts(env):
    return f"e2e-{env}.localtest.me", f"api.e2e-{env}.localtest.me"


def kube(*args, check=True, capture=True):
    return core.run(["kubectl", "--context", "kind-marketplace", *args], check=check, capture=capture)


def ensure_cluster():
    cluster = core.REPO / core.unit_map().path("cluster")
    if "marketplace" not in core.out(["kind", "get", "clusters"]).split():
        print(f"kind cluster missing: running make -C {cluster} preview-cluster-up (several minutes)")
        core.run(["make", "-C", str(cluster), "preview-cluster-up"])
    else:
        gitea.up()
        gitea.publish(core.REPO)
        kube("apply", "-f", str(cluster / "argocd" / "preview-root-app.yaml"))


def preview_secrets(env, services):
    script = core.REPO / core.unit_map().path("cluster") / "db-secrets.sh"
    core.run(["bash", str(script), f"e2e-{env}", *(n for n in services if core.unit_map().by_name(n).db)])


def k8s_value(v, fe, api):
    v = str(v)
    for h, k in K8S_HOST.items():
        v = re.sub(rf"(?<![\w.-]){h}(?=:\d)", k, v)
    v = re.sub(r"([a-z0-9-]+)\.marketplace\.svc", r"\1", v)
    return v.replace("http://localhost:3000", f"http://{fe}").replace("http://localhost:8080", f"http://{api}")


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


def preview_frontend(src, env, fe, api):
    buyer = core.unit_map(src).unit("buyer")
    builds.gen_stubs(src, buyer.path)
    ref = f"{buyer.images[0]}:{env}-preview"
    old = builds.image_id(ref)
    args = {"NEXT_PUBLIC_GTM_ID": "GTM-E2E0001", "NEXT_PUBLIC_GATEWAY_URL": f"http://{api}",
            "NEXT_PUBLIC_MEDIA_BASE_URL": f"http://{api}/listing-images", "NEXT_PUBLIC_SELLER_APP_URL": ""}
    cmd = ["docker", "build", "-q", "-t", ref, "-f", str(Path(src) / buyer.path / "Dockerfile")]
    for k, v in args.items():
        cmd += ["--build-arg", f"{k}={v}"]
    core.run(cmd + [str(src)], capture=True)
    if old and old != builds.image_id(ref):
        builds.drop_unused([old])
    return ref


def gitea_write(env, files):
    def change(tree):
        d = tree / "envs" / "e2e" / "initiatives" / env
        if d.exists():
            shutil.rmtree(d)
        if files:
            d.mkdir(parents=True)
            for name, doc in files.items():
                (d / name).write_text(yaml.dump(doc, sort_keys=False, width=1000))

    if not gitea.write(f"e2e: {'up' if files else 'down'} {env}", change):
        return
    for appset in ("e2e-infra", "e2e-services"):
        kube("-n", "argocd", "annotate", "applicationset", appset, "argocd.argoproj.io/application-set-refresh=true", "--overwrite", check=False)


def preview_apps(env):
    res = kube("-n", "argocd", "get", "applications", "-l", f"agora/preview={env}", "-o", "json", check=False)
    return json.loads(res.stdout or '{"items": []}')["items"] if res.returncode == 0 else []


def wait_apps(env, want, timeout):
    t0 = time.time()
    while time.time() - t0 < timeout:
        apps = preview_apps(env)
        if want == 0 and not apps:
            return True
        if want and len(apps) >= want:
            bad = [a["metadata"]["name"] for a in apps
                   if a.get("status", {}).get("health", {}).get("status") != "Healthy"
                   or a.get("status", {}).get("sync", {}).get("status") != "Synced"]
            if not bad:
                return True
        time.sleep(10)
    return False
