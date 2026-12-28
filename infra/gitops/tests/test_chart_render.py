import json
import subprocess
import tempfile
import unittest

from test_deploy_go_sdk_v1_manifests import DB_SERVICES, ROOT, SERVICES, container, env_of, helm, jobs, of_kind, workload, yq_docs

LIVENESS = "probes.livenessService=liveness"
PROBES = ("readinessProbe", "livenessProbe", "startupProbe")
WORKER = {"name": "search-indexer", "command": ["/indexer"], "env": {"TOMBSTONE_TTL": "30s", "GRPC_PORT": "50099"}}


def with_values(svc, values, **top):
    with tempfile.NamedTemporaryFile("w", suffix=".yaml") as file:
        json.dump({"secrets": {"enabled": True}, **values, **top}, file)
        file.flush()
        cmd = ["helm", "template", svc, str(ROOT / "chart"), "--namespace", "agora-dev", "-f", str(ROOT / "services" / f"{svc}.yaml")]
        cmd += ["-f", str(ROOT / "envs/common.yaml"), "-f", str(ROOT / "envs/dev/values.yaml"), "-f", file.name]
        return yq_docs(subprocess.run(cmd, capture_output=True, text=True, check=True).stdout)


def named(docs, kind):
    return {d["metadata"]["name"]: d for d in of_kind(docs, kind)}


def render_text(svc, sets=()):
    cmd = [
        "helm",
        "template",
        svc,
        str(ROOT / "chart"),
        "--namespace",
        "agora-dev",
        "-f",
        str(ROOT / "services" / f"{svc}.yaml"),
        "-f",
        str(ROOT / "envs/common.yaml"),
        "-f",
        str(ROOT / "envs/dev/values.yaml"),
    ]
    for s in sets:
        cmd += ["--set", s]
    return subprocess.run(cmd, capture_output=True, text=True, check=True).stdout


class ChartRender(unittest.TestCase):
    def test_default_render_matches_the_with_liveness_golden(self):
        golden = (ROOT / "tests/golden/verification.with-liveness.yaml").read_text()
        raw = render_text(
            "verification",
            ["secrets.enabled=true", "migrate.enabled=false", "networkPolicy.enabled=true", "images.agora-verification=local"],
        )
        self.assertEqual(raw, golden)
        docs = yq_docs(raw)
        self.assertEqual(of_kind(docs, "Job"), [])
        c = container(workload(docs))
        self.assertEqual(c["livenessProbe"]["grpc"].get("service"), "liveness")
        self.assertNotIn("service", c["readinessProbe"]["grpc"])
        self.assertNotIn("service", c["startupProbe"]["grpc"])

    def test_http_service_ignores_the_liveness_service_value(self):
        raw = render_text("buyer", [LIVENESS])
        c = container(workload(yq_docs(raw)))
        present = [p for p in PROBES if p in c]
        self.assertTrue(present)
        for probe in present:
            self.assertIn("httpGet", c[probe], probe)
        self.assertNotIn("service: liveness", raw)

    def test_a_service_that_does_not_run_has_no_pod_no_job_and_no_autoscaler(self):
        scaled = ["autoscaling.enabled=true", "autoscaling.type=cpu"], ["autoscaling.enabled=true", "autoscaling.type=keda"]
        for svc in SERVICES:
            for sets in ([], *scaled):
                with self.subTest(svc=svc, sets=sets):
                    off = helm(svc, sets=[*sets, "running=false"])
                    self.assertEqual(workload(off)["spec"]["replicas"], 0)
                    self.assertEqual(of_kind(off, "Job", "HorizontalPodAutoscaler", "ScaledObject"), [])
                    self.assertTrue(of_kind(off, "Service"))
            self.assertEqual(workload(helm(svc))["spec"]["replicas"], 1)
        self.assertNotIn("replicas", workload(helm("gateway", sets=scaled[0]))["spec"])

    def test_the_migrate_job_waits_for_the_database(self):
        for svc in DB_SERVICES:
            with self.subTest(svc=svc):
                (wait,) = jobs(helm(svc))[0]["spec"]["template"]["spec"]["initContainers"]
                self.assertEqual(wait["image"], "postgres:16-alpine@sha256:f2f98726820d0342055351c6e9d36e705f5bfffb3dd53ff556325114b08afb6d")
                self.assertEqual(wait["command"], ["sh", "-c", "until pg_isready -h postgres -p 5432; do sleep 2; done"])
                self.assertFalse({"env", "envFrom", "volumeMounts"} & set(wait))
                self.assertEqual(wait["securityContext"], {"runAsNonRoot": True, "runAsUser": 70, "allowPrivilegeEscalation": False})

    def test_a_worker_is_one_more_deployment_of_the_same_image(self):
        plain = with_values("search", {"workers": []})
        docs = with_values("search", {"workers": [WORKER]})
        self.assertEqual([d["kind"] for d in docs if d not in plain], ["Deployment"])
        self.assertEqual([d for d in plain if d not in docs], [])
        found = named(docs, "Deployment")
        self.assertEqual(set(found), {"search", "search-indexer"})
        own, worker = found["search"], found["search-indexer"]
        self.assertEqual(worker["spec"]["replicas"], 1)
        self.assertEqual(worker["spec"]["selector"]["matchLabels"], {"app": "search-indexer"})
        self.assertEqual(worker["spec"]["template"]["metadata"]["labels"], {"app": "search-indexer"})
        own, worker = container(own), container(worker)
        self.assertEqual((worker["name"], worker["command"]), ("search-indexer", ["/indexer"]))
        self.assertNotIn("command", own)
        self.assertEqual(env_of(worker), {**env_of(own), **WORKER["env"]})
        for key in ("image", "envFrom", "resources", *PROBES):
            self.assertEqual(worker[key], own[key], key)

    def test_a_worker_of_a_service_that_does_not_run_has_no_pod(self):
        docs = with_values("search", {"workers": [WORKER]}, running=False)
        self.assertEqual({name: d["spec"]["replicas"] for name, d in named(docs, "Deployment").items()}, {"search": 0, "search-indexer": 0})

    def test_a_volume_is_a_claim_that_one_pod_at_a_time_mounts(self):
        for running in (True, False):
            with self.subTest(running=running):
                values = {"volume": {"path": "/data", "size": "2Gi"}, "workers": [WORKER]}
                docs = with_values("search", values, running=running)
                claim = named(docs, "PersistentVolumeClaim")["search-data"]
                self.assertEqual(claim["metadata"]["annotations"], {"argocd.argoproj.io/sync-options": "Delete=false,Prune=false"})
                self.assertEqual(claim["spec"], {"accessModes": ["ReadWriteOnce"], "resources": {"requests": {"storage": "2Gi"}}})
                found = named(docs, "Deployment")
                spec = found["search"]["spec"]
                self.assertEqual(spec["strategy"], {"type": "Recreate"})
                self.assertEqual(spec["template"]["spec"]["volumes"], [{"name": "data", "persistentVolumeClaim": {"claimName": "search-data"}}])
                self.assertEqual(container(found["search"])["volumeMounts"], [{"name": "data", "mountPath": "/data"}])
                self.assertNotIn("volumes", found["search-indexer"]["spec"]["template"]["spec"])
                self.assertNotIn("volumeMounts", container(found["search-indexer"]))


if __name__ == "__main__":
    unittest.main()
