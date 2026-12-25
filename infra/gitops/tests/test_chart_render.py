import subprocess
import unittest

from test_deploy_go_sdk_v1_manifests import DB_SERVICES, ROOT, SERVICES, container, helm, jobs, of_kind, workload, yq_docs

LIVENESS = "probes.livenessService=liveness"
PROBES = ("readinessProbe", "livenessProbe", "startupProbe")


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
                self.assertEqual(wait["image"], "postgres:16-alpine")
                self.assertEqual(wait["command"], ["sh", "-c", "until pg_isready -h postgres -p 5432; do sleep 2; done"])
                self.assertFalse({"env", "envFrom", "volumeMounts"} & set(wait))
                self.assertEqual(wait["securityContext"], {"runAsNonRoot": True, "runAsUser": 70, "allowPrivilegeEscalation": False})


if __name__ == "__main__":
    unittest.main()
