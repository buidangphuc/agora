import json
import re
import subprocess
import tempfile
import unittest
from pathlib import Path

from test_deploy_go_sdk_v1_manifests import DB_SERVICES, SERVICES, container, env_of, helm, jobs, workload

ROOT = Path(__file__).resolve().parent.parent
APPSET = ROOT / "preview/appset-e2e.yaml"
PREVIEW_ROOT = ROOT.parents[1] / "infra/cluster/argocd/preview-root-app.yaml"
INFRA = sorted((ROOT / "platform/infra").glob("*.yaml")) + [ROOT / "platform/postgres/postgres.yaml"]


def yq_docs(path: Path) -> list:
    out = subprocess.run(["yq", "-o=json", "-I=0", ".", str(path)], capture_output=True, text=True, check=True).stdout
    return [json.loads(line) for line in out.splitlines() if line.strip() and line.strip() != "null"]


class InfraIsNamespaceAgnostic(unittest.TestCase):
    def test_no_hardcoded_marketplace_namespace_or_fqdn(self):
        for f in INFRA:
            with self.subTest(file=f.name):
                text = f.read_text()
                self.assertNotRegex(text, r"(?m)^\s*namespace:\s*marketplace\s*$")
                self.assertNotIn("namespace: marketplace }", text)
                self.assertNotIn(".marketplace.svc", text)

    def test_redpanda_advertises_its_own_namespace(self):
        text = (ROOT / "platform/infra/redpanda.yaml").read_text()
        self.assertIn("--advertise-kafka-addr=PLAINTEXT://redpanda.$(POD_NAMESPACE).svc:9092", text)
        self.assertIn("fieldPath: metadata.namespace", text)

    def test_flipt_serves_both_ports_in_any_namespace_and_keeps_its_flags(self):
        docs = {d["kind"]: d for d in yq_docs(ROOT / "platform/infra/flipt.yaml")}
        self.assertEqual([d["metadata"].get("namespace") for d in docs.values()], [None] * len(docs))
        self.assertEqual({p["name"]: p["port"] for p in docs["Service"]["spec"]["ports"]}, {"grpc": 9000, "http": 8080})
        self.assertEqual(docs["Service"]["metadata"]["name"], "flipt")
        pod = docs["Deployment"]["spec"]["template"]["spec"]
        claims = {v["name"]: v["persistentVolumeClaim"]["claimName"] for v in pod["volumes"]}
        mounts = {m["mountPath"]: claims[m["name"]] for m in pod["containers"][0]["volumeMounts"]}
        self.assertEqual(mounts, {"/var/opt/flipt": docs["PersistentVolumeClaim"]["metadata"]["name"]})


class PreviewApplicationSets(unittest.TestCase):
    def setUp(self):
        self.docs = {d["metadata"]["name"]: d for d in yq_docs(APPSET)}

    def test_both_appsets_are_driven_by_initiative_files(self):
        self.assertEqual(set(self.docs), {"e2e-infra", "e2e-services"})
        infra_git = self.docs["e2e-infra"]["spec"]["generators"][0]["git"]
        svc_git = self.docs["e2e-services"]["spec"]["generators"][0]["matrix"]["generators"][0]["git"]
        for g in (infra_git, svc_git):
            self.assertEqual(g["files"], [{"path": "envs/e2e/initiatives/*/env.yaml"}])

    def test_each_initiative_gets_its_own_namespace_and_cascading_delete(self):
        for name, d in self.docs.items():
            with self.subTest(appset=name):
                t = d["spec"]["template"]
                self.assertEqual(t["spec"]["destination"]["namespace"], "e2e-{{.id}}")
                self.assertIn("resources-finalizer.argocd.argoproj.io", t["metadata"]["finalizers"])
                self.assertIn("CreateNamespace=true", t["spec"]["syncPolicy"]["syncOptions"])

    def test_services_use_prod_chart_and_baseline_then_e2e_layers(self):
        helm = self.docs["e2e-services"]["spec"]["template"]["spec"]["sources"][1]["helm"]
        self.assertEqual(helm["valueFiles"], [
            "$values/services/{{.name}}.yaml",
            "$values/envs/e2e.yaml",
            "$values/envs/e2e/initiatives/{{.id}}/{{.name}}.yaml",
        ])
        self.assertEqual(self.docs["e2e-services"]["spec"]["template"]["spec"]["sources"][1]["path"], "chart")

    def test_preview_root_only_watches_the_preview_dir(self):
        root = yq_docs(PREVIEW_ROOT)[0]
        self.assertEqual(root["spec"]["source"]["path"], "preview")


class PreviewsReadTheGeneratedSecrets(unittest.TestCase):
    def test_only_database_services_read_a_secret(self):
        for svc in SERVICES:
            with self.subTest(svc=svc):
                docs = helm(svc, sets=[] if svc in DB_SERVICES else ["secrets.enabled=false"])
                read = [container(d).get("envFrom") for d in (workload(docs), *jobs(docs))]
                want = [[{"secretRef": {"name": f"{svc}-{kind}"}}] for kind in ("env", "migrate")]
                self.assertEqual(read, want if svc in DB_SERVICES else [None])
                self.assertNotIn("DATABASE_URL", {name for d in (workload(docs), *jobs(docs)) for name in env_of(container(d))})

    def test_the_file_of_the_preview_sets_the_images_and_no_policy_is_rendered(self):
        with tempfile.NamedTemporaryFile("w", suffix=".yaml") as f:
            f.write("images: {agora-referral: sha-abc, agora-growth-migrations: sha-def}\nenv:\n  LOG_KEY_FP_SECRET: local\n")
            f.flush()
            out = subprocess.run(["helm", "template", "referral", str(ROOT / "chart"), "--namespace", "e2e-x",
                                  "-f", str(ROOT / "services/referral.yaml"), "-f", str(ROOT / "envs/e2e.yaml"), "-f", f.name],
                                 capture_output=True, text=True, check=True).stdout
        kinds = set(re.findall(r"(?m)^kind: (\w+)", out))
        self.assertEqual(kinds, {"Deployment", "Job", "Service", "ServiceAccount"})
        self.assertIn("agora-referral:sha-abc", out)
        self.assertIn("agora-growth-migrations:sha-def", out)
        self.assertNotIn("postgres://", out)


if __name__ == "__main__":
    unittest.main()
