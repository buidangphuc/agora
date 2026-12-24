import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

from test_deploy_go_sdk_v1_manifests import ROOT, kustomize, local_services, of_kind, staging_services, yq_docs

WORKSPACE = ROOT.parents[1]
sys.path.insert(0, str(WORKSPACE / "tools/devenv"))
import gitea  # noqa: E402

REG = "localhost:5001"
RAW_APPS = ("recsys", "featurestore", "analytics", "search-indexer", "modelserve")
COMPOSE_FILES = ("infra/compose/services.yaml", "compose.yaml", "infra/compose/infra.yaml")


def docs_of(path):
    return yq_docs(path.read_text())


def push_list():
    values = docs_of(ROOT / "envs/local.yaml")[0]
    return [(key, values["imageSources"].get(key, f"{key}:local")) for key in values["images"]]


def local_images():
    return docs_of(ROOT / "envs/local.yaml")[0]["images"]


def kustomization(app):
    return docs_of(ROOT / "platform" / app / "kustomization.yaml")[0]


def applications():
    for path in sorted((ROOT / "apps").glob("*.yaml")):
        for doc in of_kind(docs_of(path), "Application"):
            yield doc


def platform_manifests():
    for path in sorted((ROOT / "platform").rglob("*.yaml")):
        yield path.relative_to(ROOT), docs_of(path)


def pod_specs(node):
    if isinstance(node, dict):
        if isinstance(node.get("containers"), list):
            yield node
        for value in node.values():
            yield from pod_specs(value)
    elif isinstance(node, list):
        for value in node:
            yield from pod_specs(value)


def containers_of(pod):
    return pod.get("initContainers", []) + pod["containers"]


class KustomizeImages(unittest.TestCase):
    def test_raw_apps_take_every_local_image_tag_from_their_kustomization(self):
        for app in RAW_APPS:
            with self.subTest(app=app):
                for path in (ROOT / "platform" / app).glob("*.yaml"):
                    if path.name != "kustomization.yaml":
                        self.assertEqual(re.findall(rf"{REG}/[a-z0-9-]+:\S+", path.read_text()), [], path.name)
                tags = {e["name"]: e["newTag"] for e in kustomization(app)["images"]}
                images = {
                    c["image"]
                    for doc in kustomize(ROOT / "platform" / app)
                    for pod in pod_specs(doc)
                    for c in containers_of(pod)
                    if c["image"].startswith(f"{REG}/")
                }
                self.assertTrue(images)
                for image in images:
                    name, _, tag = image.rpartition(":")
                    self.assertEqual(tags.get(name), tag, image)

    def test_kustomization_tags_equal_the_local_values(self):
        values = local_images()
        apps = {a["spec"].get("source", {}).get("path"): a for a in applications()}
        for app in RAW_APPS:
            with self.subTest(app=app):
                for entry in kustomization(app)["images"]:
                    key = entry["name"].removeprefix(f"{REG}/")
                    self.assertEqual(entry["newTag"], str(values[key]), entry["name"])
                self.assertNotIn("directory", apps[f"platform/{app}"]["spec"]["source"])


class PushList(unittest.TestCase):
    def test_push_list_names_compose_images_and_covers_every_pulled_repo(self):
        push = push_list()
        declared = set()
        for name in COMPOSE_FILES:
            for doc in docs_of(WORKSPACE / name):
                declared |= {s["image"] for s in doc.get("services", {}).values() if "image" in s}
        self.assertEqual([src for _, src in push if src not in declared], [])
        self.assertLessEqual(set(docs_of(ROOT / "envs/local.yaml")[0]["imageSources"]), set(local_images()))
        pulled = set()
        for path in (ROOT / "platform").rglob("*.yaml"):
            pulled |= set(re.findall(rf"{REG}/([a-z0-9-]+)", path.read_text()))
        pulled |= {f"agora-{svc}" for svc in local_services()}
        self.assertEqual(pulled - {key for key, _ in push}, set())

    def test_image_script_plans_exactly_the_list_of_the_values_file(self):
        script = str(WORKSPACE / "infra/cluster/images/images.sh")
        env = {**os.environ, "DRY_RUN": "1", "ALLOW_DIRTY": "1", "TAG": "0123456789ab"}
        env.pop("RELEASE_ENV", None)

        def plan(command):
            out = subprocess.run(["bash", script, command], env=env, capture_output=True, text=True, check=True).stdout
            return [tuple(m) for m in re.findall(rf"^\[dry-run\] (\S+) -> {REG}/([a-z0-9-]+):0123456789ab;", out, re.M)]

        self.assertEqual(plan("push"), [(source, key) for key, source in push_list()])
        staging = docs_of(ROOT / "envs/staging/values.yaml")[0]["images"]
        self.assertEqual({key for _, key in plan("release")}, set(staging))
        self.assertEqual(set(staging), {f"agora-{svc}" for svc in staging_services()})
        refused = subprocess.run(["bash", script, "release"], env={**env, "RELEASE_ENV": "prod"}, capture_output=True)
        self.assertEqual(refused.returncode, 2)

    def test_image_push_changes_only_tags(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "infra/cluster/images").mkdir(parents=True)
            shutil.copy(WORKSPACE / "infra/cluster/images/images.sh", root / "infra/cluster/images/images.sh")
            shutil.copytree(ROOT / "envs", root / "infra/gitops/envs")
            shutil.copytree(ROOT / "platform", root / "infra/gitops/platform")
            docker = root / "bin/docker"
            docker.parent.mkdir()
            docker.write_text('#!/bin/sh\n[ "$1" = image ] && echo sha256:0123456789abcdef\nexit 0\n')
            docker.chmod(0o755)
            env = {**os.environ, "PATH": f"{docker.parent}:{os.environ['PATH']}"}
            for name in ("TAG", "DRY_RUN", "RELEASE_ENV"):
                env.pop(name, None)
            subprocess.run(["bash", str(root / "infra/cluster/images/images.sh"), "push"], env=env, check=True, capture_output=True)
            changed = 0
            for before in sorted((ROOT / "platform").glob("*/kustomization.yaml")):
                after = root / "infra/gitops" / before.relative_to(ROOT)
                old, new = docs_of(before)[0], docs_of(after)[0]
                for entry in old.get("images", []):
                    entry["newTag"] = "sha-0123456789ab"
                    changed += 1
                with self.subTest(app=before.parent.name):
                    self.assertEqual(new, old)
            self.assertGreater(changed, 0)

    def test_modelserve_runs_only_pushed_local_images(self):
        repos = {key for key, _ in push_list()}
        deployments = {d["metadata"]["name"]: d for d in of_kind(kustomize(ROOT / "platform/modelserve"), "Deployment")}
        for name in ("modelserve", "tei-embed", "tei-rerank"):
            with self.subTest(deployment=name):
                images = [c["image"] for c in containers_of(deployments[name]["spec"]["template"]["spec"])]
                self.assertTrue(images)
                for image in images:
                    self.assertTrue(image.startswith(f"{REG}/"), image)
                    self.assertNotIn("ghcr.io", image)
                    self.assertNotIn("agora/", image)
                    repo = image.removeprefix(f"{REG}/").rpartition(":")[0]
                    self.assertIn(repo, repos)
                    if name.startswith("tei-"):
                        self.assertEqual(repo, "tei-fake")

    def test_no_third_party_image_floats(self):
        seen, wrong = 0, []
        for path, docs in platform_manifests():
            for doc in docs:
                for pod in pod_specs(doc):
                    for c in containers_of(pod):
                        image = c["image"]
                        seen += 1
                        if image.startswith(f"{REG}/"):
                            continue
                        last = image.split("/")[-1]
                        tag = last.partition(":")[2]
                        name = image.rpartition(":")[0]
                        if not tag or tag == "latest" or name.removeprefix("docker.io/") == "minio/mc":
                            wrong.append(f"{path}: {image}")
        self.assertGreater(seen, 0)
        self.assertEqual(wrong, [])


class Publishing(unittest.TestCase):
    def setUp(self):
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.tmp = Path(scratch.name)
        self.checkout = self.tmp / "agora"
        self.git(self.tmp, "init", "-q", "--bare", "-b", "main", "gitops.git")
        self.git(self.tmp, "init", "-q", "-b", "main", "agora")
        self.put("infra/gitops/kept.yaml", "old")
        self.put("infra/gitops/gone.yaml", "gone")
        self.git(self.checkout, "add", "-A")
        self.git(self.checkout, "commit", "-q", "-m", "seed")
        self.git(self.checkout, "remote", "add", "origin", "https://example.invalid/agora.git")
        patcher = mock.patch.object(gitea, "remote", lambda repo: str(self.tmp / f"{repo}.git"))
        patcher.start()
        self.addCleanup(patcher.stop)
        secret = mock.patch.object(gitea, "SECRET", self.tmp / "password")
        secret.start()
        self.addCleanup(secret.stop)

    def git(self, cwd, *args):
        cmd = ["git", "-c", "user.name=t", "-c", "user.email=t@local", *args]
        return subprocess.run(cmd, cwd=cwd, check=True, capture_output=True, text=True).stdout

    def put(self, name, text):
        path = self.checkout / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)

    def published(self, name):
        return self.git(self.tmp / "gitops.git", "show", f"main:{name}")

    def names(self):
        return set(self.git(self.tmp / "gitops.git", "ls-tree", "-r", "--name-only", "main").split())

    def test_gitops_publish_never_commits_or_pushes_in_the_checkout(self):
        gitea.publish(self.checkout)
        self.assertEqual(self.names(), {"kept.yaml", "gone.yaml"})
        self.put("infra/gitops/kept.yaml", "new")
        (self.checkout / "infra/gitops/gone.yaml").unlink()
        state = [("rev-list", "--all"), ("status", "--porcelain"), ("remote", "-v"), ("diff", "--cached")]
        before = [self.git(self.checkout, *cmd) for cmd in state]
        gitea.publish(self.checkout)
        self.assertEqual([self.git(self.checkout, *cmd) for cmd in state], before)
        self.assertEqual(self.names(), {"kept.yaml"})
        self.assertEqual(self.published("kept.yaml"), "new")

    def test_publishing_keeps_preview_and_release_files(self):
        gitea.publish(self.checkout)
        only_in_gitea = ("envs/e2e/initiatives/x/env.yaml", "envs/dev/releases/ordering.yaml")

        def add(tree):
            for name in only_in_gitea:
                (tree / name).parent.mkdir(parents=True, exist_ok=True)
                (tree / name).write_text("x")

        gitea.write("add", add)
        self.put("infra/gitops/kept.yaml", "new")
        gitea.publish(self.checkout)
        self.assertEqual(self.names(), {"kept.yaml", "gone.yaml", *only_in_gitea})
        self.assertEqual(self.published("kept.yaml"), "new")


class Rollouts(unittest.TestCase):
    def test_single_replica_deployment_on_a_single_writer_claim_is_recreated(self):
        claims, deployments = set(), []
        for path, docs in platform_manifests():
            for claim in of_kind(docs, "PersistentVolumeClaim"):
                if "ReadWriteOnce" in claim["spec"].get("accessModes", []):
                    claims.add(claim["metadata"]["name"])
            deployments += [(str(path), d) for d in of_kind(docs, "Deployment")]
        mounting = [
            (path, d)
            for path, d in deployments
            if any(
                (v.get("persistentVolumeClaim") or {}).get("claimName") in claims
                for v in d["spec"]["template"]["spec"].get("volumes", [])
            )
        ]
        self.assertTrue(mounting)
        wrong = [
            path
            for path, d in mounting
            if d["spec"].get("replicas", 1) == 1 and (d["spec"].get("strategy") or {}).get("type") != "Recreate"
        ]
        self.assertEqual(wrong, [])

    def test_redpanda_data_dir_is_on_a_claim_its_user_can_write(self):
        docs = docs_of(ROOT / "platform/infra/redpanda.yaml")
        claims = {d["metadata"]["name"] for d in of_kind(docs, "PersistentVolumeClaim")}
        deploy = next(d for d in of_kind(docs, "Deployment") if d["metadata"]["name"] == "redpanda")
        pod = deploy["spec"]["template"]["spec"]
        c = next(c for c in pod["containers"] if c["name"] == "redpanda")
        mounted = [m["name"] for m in c.get("volumeMounts", []) if m["mountPath"] == "/var/lib/redpanda/data"]
        self.assertEqual(len(mounted), 1)
        volume = next(v for v in pod["volumes"] if v["name"] == mounted[0])
        self.assertIn((volume.get("persistentVolumeClaim") or {}).get("claimName"), claims)
        self.assertEqual(pod["securityContext"]["fsGroup"], 101)


class Applications(unittest.TestCase):
    def test_an_application_that_needs_an_operator_retries_until_the_operator_is_up(self):
        operator_groups = ("external-secrets.io", "keda.sh", "argoproj.io")
        waiting = {}
        for path in sorted((ROOT / "apps").glob("*.yaml")):
            for doc in docs_of(path):
                if doc["kind"] == "ApplicationSet":
                    waiting[doc["metadata"]["name"]] = doc["spec"]["template"]["spec"]
                    continue
                source = doc["spec"].get("source", {}).get("path", "")
                if not source.startswith("platform/"):
                    continue
                groups = {
                    d["apiVersion"].split("/")[0]
                    for f in (ROOT / source).glob("*.yaml")
                    if f.name not in ("kustomization.yaml", "values.yaml")
                    for d in docs_of(f)
                }
                if groups & set(operator_groups):
                    waiting[doc["metadata"]["name"]] = doc["spec"]
        self.assertLessEqual({"marketplace-services", "marketplace-staging-kind", "analytics", "mlflow", "finetune"}, set(waiting))
        for name, spec in waiting.items():
            with self.subTest(application=name):
                retry = spec["syncPolicy"].get("retry") or {}
                self.assertGreaterEqual(retry.get("limit", 0), 30)
                self.assertEqual(retry.get("backoff"), {"duration": "10s", "factor": 2, "maxDuration": "1m"})
                self.assertIs(retry.get("refresh"), True)

    def test_no_two_applications_sync_the_same_path(self):
        apps = [
            (
                a["metadata"]["name"],
                a["spec"]["source"]["path"].strip("/"),
                bool((a["spec"]["source"].get("directory") or {}).get("recurse")),
            )
            for a in applications()
            if (a["spec"].get("source") or {}).get("path")
        ]
        self.assertTrue(apps)
        paths = [path for _, path, _ in apps]
        self.assertEqual(sorted({p for p in paths if paths.count(p) > 1}), [])
        for name, path, recurse in apps:
            if recurse:
                self.assertEqual([o for o, other, _ in apps if other.startswith(path + "/")], [], name)


if __name__ == "__main__":
    unittest.main()
