import os
import subprocess
import tempfile
import unittest
from pathlib import Path

from test_deploy_go_sdk_v1_manifests import ROOT, WORKSPACE, baseline, env_of, of_kind, yq_docs

DEV = ROOT / "envs/dev"
SERVICES = sorted(p.stem for p in (DEV / "services").glob("*.yaml"))
CLUSTER = WORKSPACE / "infra/cluster"
KUBECTL = """#!/usr/bin/env bash
set -euo pipefail
[ "$1 $2" = "--context kind-marketplace" ] || exit 9
shift 2
case "$*" in
  "create namespace agora-dev "*|"apply -f -") cat >/dev/null </dev/null ;;
  "-n agora-dev get secret "*) [ -d "$STORE/$5" ] ;;
  "-n agora-dev create -f -")
    manifest="$(cat)"
    name="$(yq '.metadata.name' <<<"$manifest")"
    mkdir "$STORE/$name"
    for key in $(yq '.data | keys | .[]' <<<"$manifest"); do
      yq ".data.$key" <<<"$manifest" | base64 -d > "$STORE/$name/$key"
    done ;;
  *) exit 9 ;;
esac
"""


def appsets():
    return {d["metadata"]["name"]: d["spec"] for d in yq_docs((ROOT / "dev/appset-dev.yaml").read_text())}


def render(service):
    helm = appsets()["dev-services"]["template"]["spec"]["sources"][1]["helm"]
    cmd = ["helm", "template", service, str(ROOT / "chart"), "--namespace", "agora-dev"]
    for f in helm["valueFiles"]:
        cmd += ["-f", str(ROOT / f.replace("$values/", "").replace("{{.name}}", service))]
    for p in helm["parameters"]:
        cmd += ["--set-string", f"{p['name'].replace('{{.name}}', service)}={p['value'].replace('{{.tag}}', 'sha-1').replace('{{.migrateTag}}', 'sha-2')}"]
    res = subprocess.run(cmd, capture_output=True, text=True)
    assert res.returncode == 0, res.stderr
    return yq_docs(res.stdout)


class DevEnvironment(unittest.TestCase):
    def test_release_files_are_read_at_the_head_and_settings_at_their_revision(self):
        for name, spec in appsets().items():
            with self.subTest(appset=name):
                generator = spec["generators"][0]
                git = generator.get("git") or generator["matrix"]["generators"][0]["git"]
                self.assertEqual(git["revision"], "main")
                self.assertTrue(all(f["path"].startswith("envs/dev/releases/") for f in git["files"]))
                template = spec["template"]["spec"]
                for source in template.get("sources") or [template["source"]]:
                    self.assertEqual(source["targetRevision"], "{{.configRevision}}")

    def test_removing_a_release_file_keeps_the_stores(self):
        self.assertTrue(appsets()["dev-platform"]["syncPolicy"]["preserveResourcesOnDeletion"])

    def test_dev_services_run_the_released_image_inside_their_own_namespace(self):
        self.assertGreaterEqual(len(SERVICES), 4)
        for service in SERVICES:
            with self.subTest(service=service):
                docs = render(service)
                deployment = of_kind(docs, "Deployment")[0]
                pods = [(deployment["spec"]["template"]["spec"], "sha-1"), *((j["spec"]["template"]["spec"], "sha-2") for j in of_kind(docs, "Job"))]
                for pod, tag in pods:
                    for container in pod["containers"]:
                        self.assertEqual(container["image"], f"localhost:5001/agora-{service}:{tag}")
                        for name, value in env_of(container).items():
                            self.assertNotIn(".marketplace", str(value), name)
                self.assertEqual({d["metadata"].get("namespace", "agora-dev") for d in docs}, {"agora-dev"})

    def test_the_secrets_of_dev_are_named_not_committed(self):
        for service in ("audit", "identity", "promotion", "referral"):
            with self.subTest(service=service):
                docs = render(service)
                for kind in ("Deployment", "Job"):
                    container = of_kind(docs, kind)[0]["spec"]["template"]["spec"]["containers"][0]
                    self.assertEqual(container["envFrom"], [{"secretRef": {"name": f"{service}-env"}}])
                    self.assertFalse({"DATABASE_URL", "JWT_PRIVATE_KEY"} & set(env_of(container)))
        committed = "".join(p.read_text() for p in DEV.rglob("*.yaml"))
        self.assertNotIn("PRIVATE KEY", committed)
        self.assertNotIn("postgres://", committed)

    def test_the_secrets_of_dev_are_generated_once(self):
        with tempfile.TemporaryDirectory() as tmp:
            store = Path(tmp) / "store"
            store.mkdir()
            kubectl = Path(tmp) / "kubectl"
            kubectl.write_text(KUBECTL)
            kubectl.chmod(0o755)
            env = {**os.environ, "PATH": f"{tmp}:{os.environ['PATH']}", "STORE": str(store)}

            def run():
                res = subprocess.run(["bash", str(CLUSTER / "dev-secrets.sh")], env=env, capture_output=True, text=True)
                self.assertEqual(res.returncode, 0, res.stderr)
                return {str(p.relative_to(store)): p.read_text() for p in store.rglob("*") if p.is_file()}, res.stdout + res.stderr

            first, output = run()
            second, again = run()
        read = {e["secretRef"]["name"] for service in SERVICES for d in of_kind(render(service), "Deployment", "Job")
                for c in d["spec"]["template"]["spec"]["containers"] for e in c.get("envFrom", [])}
        self.assertEqual(set(first), {f"{name}/{key}" for name in read for key in baseline(name.removesuffix("-env"))["secrets"]["keys"]})
        random = [value for name, value in first.items() if name.endswith(("/ERASURE_TOMBSTONE_SECRET", "/LOG_KEY_FP_SECRET", "/REFRESH_TOKEN_HMAC_SECRET"))]
        self.assertGreaterEqual(len(random), 5)
        self.assertEqual(len(set(random)), len(random))
        for value in random:
            self.assertRegex(value, r"\A[0-9a-f]{64}\Z")
        self.assertIn("PRIVATE KEY", first["identity-env/JWT_PRIVATE_KEY"])
        self.assertEqual(second, first)
        for name, value in first.items():
            if not name.endswith("/JWT_KID"):
                self.assertNotIn(value.strip(), output + again, name)

    def test_the_secrets_exist_before_the_first_sync(self):
        plan = subprocess.run(["make", "-n", "-C", str(CLUSTER), "dev-cluster-up"], capture_output=True, text=True, check=True).stdout
        self.assertLess(plan.index("dev-secrets.sh"), plan.index("dev-root-app.yaml"))

    def test_the_stores_of_dev_exist(self):
        include = yq_docs((DEV / "stores.yaml").read_text())[0]["stores"].strip("{}").split(",")
        self.assertIn("postgres/postgres.yaml", include)
        for path in include:
            self.assertTrue((ROOT / "platform" / path).is_file(), path)


if __name__ == "__main__":
    unittest.main()
