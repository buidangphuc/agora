"""Task 2.2 (sharing-go-sdk-v1): team-sharing renders ENV per environment and a database-independent liveness probe.

Scenarios: "Missing ENV or GRPC_PORT is refused" (ENV set by overlays, GRPC_PORT from the image);
"Database loss flips health to NOT_SERVING" (liveness probe targets the liveness health service).
Run: python3 -m unittest platform-gitops.tests.test_sharing_env_manifests -v   (from the repo root)
"""
import json
import subprocess
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
BASE = ROOT / "services/team-sharing.yaml"
OVERLAYS = {"local": ROOT / "envs/local.yaml", "staging": ROOT / "envs/staging/values.yaml"}


def yq_json(text: str) -> dict:
    out = subprocess.run(["yq", "-o=json", "-I=0", ".", "-"], input=text,
                         capture_output=True, text=True, check=True).stdout.strip()
    return json.loads(out) if out and out != "null" else {}


def render(overlay):
    cmd = ["helm", "template", "t", str(ROOT / "charts/service"), "-f", str(BASE), "-f", str(overlay)]
    out = subprocess.run(cmd, capture_output=True, text=True, check=True).stdout
    for doc in out.split("\n---"):
        d = yq_json(doc)
        if d.get("kind") == "Deployment":
            return d["spec"]["template"]["spec"]["containers"][0]
    raise AssertionError("no Deployment rendered")


def env_of(container) -> dict:
    return {e["name"]: e.get("value") for e in container.get("env", [])}


class SharingEnvManifests(unittest.TestCase):
    def test_env_rendered_per_overlay_missing_env_is_refused(self):
        for name, overlay in OVERLAYS.items():
            with self.subTest(env=name):
                self.assertEqual(env_of(render(overlay)).get("ENV"), name)

    def test_grpc_port_not_set_by_manifests_comes_from_image(self):
        for name, overlay in OVERLAYS.items():
            with self.subTest(env=name):
                self.assertNotIn("GRPC_PORT", env_of(render(overlay)))

    def test_database_url_not_inlined_in_env(self):
        for name, overlay in OVERLAYS.items():
            with self.subTest(env=name):
                self.assertNotIn("DATABASE_URL", env_of(render(overlay)))

    def test_liveness_probe_uses_liveness_service_database_loss_flips_health(self):
        for name, overlay in OVERLAYS.items():
            with self.subTest(env=name):
                c = render(overlay)
                self.assertEqual(c["livenessProbe"]["grpc"].get("service"), "liveness")
                self.assertNotIn("service", c["readinessProbe"]["grpc"])


if __name__ == "__main__":
    unittest.main()
