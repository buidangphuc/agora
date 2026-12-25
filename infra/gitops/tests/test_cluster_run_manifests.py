import json
import subprocess
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
WORKSPACE = ROOT.parents[1]


def docs_of(path):
    out = subprocess.run(["yq", "-o=json", "-I=0", ".", str(path)], capture_output=True, text=True, check=True).stdout
    return [d for d in map(json.loads, out.splitlines()) if d]


def platform_docs(*kinds):
    for path in sorted((ROOT / "platform").glob("*/*.yaml")):
        for doc in docs_of(path):
            if doc.get("kind") in kinds:
                yield doc


def claims_of(pod):
    return {(v.get("persistentVolumeClaim") or {}).get("claimName") for v in pod.get("volumes", [])} - {None}


class ClusterRun(unittest.TestCase):
    def test_an_application_source_has_no_empty_option(self):
        sources = {}
        for path in [*(WORKSPACE / "infra/cluster/argocd").glob("*.yaml"), *(ROOT / "environments").glob("*.yaml"), *(ROOT / "preview").glob("*.yaml")]:
            for d in docs_of(path):
                spec = d["spec"]["template"]["spec"] if d["kind"] == "ApplicationSet" else d["spec"]
                for n, source in enumerate(spec.get("sources") or [spec["source"]]):
                    sources[f"{d['metadata']['name']}/{n}"] = source
        self.assertGreater(len(sources), 5)
        self.assertEqual({name: s for name, s in sources.items() if any(v == {} for v in s.values())}, {})

    def test_the_buyer_probe_does_not_need_the_gateway(self):
        path = docs_of(ROOT / "services/buyer.yaml")[0]["healthPath"]
        self.assertEqual(path, "/robots.txt")
        route = (WORKSPACE / "apps/buyer/src/app/robots.ts").read_text()
        self.assertNotRegex(route, r"\b(async|await|fetch)\b")

    def test_mlflow_runs_one_worker_inside_its_memory_limit(self):
        deployment = next(d for d in platform_docs("Deployment") if d["metadata"]["name"] == "mlflow")
        container = deployment["spec"]["template"]["spec"]["containers"][0]
        self.assertRegex(" ".join(container["args"]), r"mlflow server .*--workers 1\b")
        env = {e["name"]: e.get("value") for e in container["env"]}
        self.assertEqual(env.get("MLFLOW_SERVER_ENABLE_JOB_EXECUTION"), "false")

    def test_a_claim_only_a_scheduled_job_binds_does_not_hold_the_application_health(self):
        served, scheduled = set(), set()
        for d in platform_docs("Deployment", "StatefulSet"):
            served |= claims_of(d["spec"]["template"]["spec"])
        for d in platform_docs("CronJob"):
            scheduled |= claims_of(d["spec"]["jobTemplate"]["spec"]["template"]["spec"])
        waiting = scheduled - served
        self.assertIn("featurestore-data", waiting)
        for claim in platform_docs("PersistentVolumeClaim"):
            if claim["metadata"]["name"] in waiting:
                with self.subTest(claim=claim["metadata"]["name"]):
                    annotations = claim["metadata"].get("annotations") or {}
                    self.assertEqual(annotations.get("argocd.argoproj.io/ignore-healthcheck"), "true")


if __name__ == "__main__":
    unittest.main()
