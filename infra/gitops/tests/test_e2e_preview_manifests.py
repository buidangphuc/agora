import json
import subprocess
import unittest
from pathlib import Path

from test_deploy_go_sdk_v1_manifests import DB_SERVICES, SERVICES, container, env_of, helm, jobs, workload

ROOT = Path(__file__).resolve().parent.parent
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


class ServicesReadTheGeneratedSecrets(unittest.TestCase):
    def test_only_database_services_read_a_secret(self):
        for svc in SERVICES:
            with self.subTest(svc=svc):
                docs = helm(svc, sets=[] if svc in DB_SERVICES else ["secrets.enabled=false"])
                read = [container(d).get("envFrom") for d in (workload(docs), *jobs(docs))]
                want = [[{"secretRef": {"name": f"{svc}-{kind}"}}] for kind in ("env", "migrate")]
                self.assertEqual(read, want if svc in DB_SERVICES else [None])
                self.assertNotIn("DATABASE_URL", {name for d in (workload(docs), *jobs(docs)) for name in env_of(container(d))})

if __name__ == "__main__":
    unittest.main()
