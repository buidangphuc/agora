import subprocess
import unittest

from test_deploy_go_sdk_v1_manifests import ROOT, container, of_kind, workload, yq_docs

LIVENESS = "probes.livenessService=liveness"
PROBES = ("readinessProbe", "livenessProbe", "startupProbe")


def render_text(svc, sets=()):
    cmd = [
        "helm",
        "template",
        svc,
        str(ROOT / "charts/service"),
        "--namespace",
        "marketplace",
        "-f",
        str(ROOT / "envs/local.yaml"),
        "-f",
        str(ROOT / "services" / f"{svc}.yaml"),
    ]
    for s in sets:
        cmd += ["--set", s]
    return subprocess.run(cmd, capture_output=True, text=True, check=True).stdout


class ChartRender(unittest.TestCase):
    def test_default_render_matches_the_with_liveness_golden(self):
        golden = (ROOT / "tests/golden/team-verification.with-liveness.yaml").read_text()
        raw = render_text(
            "team-verification",
            ["migrate.enabled=false", "networkPolicy.enabled=true", "images.team-verification=local"],
        )
        self.assertEqual(raw, golden)
        docs = yq_docs(raw)
        self.assertEqual(of_kind(docs, "Job"), [])
        c = container(workload(docs))
        self.assertEqual(c["livenessProbe"]["grpc"].get("service"), "liveness")
        self.assertNotIn("service", c["readinessProbe"]["grpc"])
        self.assertNotIn("service", c["startupProbe"]["grpc"])

    def test_http_service_ignores_the_liveness_service_value(self):
        raw = render_text("team-frontend", [LIVENESS])
        c = container(workload(yq_docs(raw)))
        present = [p for p in PROBES if p in c]
        self.assertTrue(present)
        for probe in present:
            self.assertIn("httpGet", c[probe], probe)
        self.assertNotIn("service: liveness", raw)

    def test_canary_rollout_carries_the_liveness_service(self):
        docs = yq_docs(render_text("team-verification", ["rollout.enabled=true", LIVENESS]))
        rollout = workload(docs)
        self.assertEqual(rollout["kind"], "Rollout")
        c = container(rollout)
        self.assertEqual(c["livenessProbe"]["grpc"].get("service"), "liveness")
        self.assertNotIn("service", c["readinessProbe"]["grpc"])
        self.assertNotIn("service", c["startupProbe"]["grpc"])


if __name__ == "__main__":
    unittest.main()
