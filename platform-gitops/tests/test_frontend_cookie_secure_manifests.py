"""Manifest checks for change frontend-cookie-secure, task 1.6.

stdlib unittest + `yq` (mikefarah), like the other platform-gitops manifest tests.
Run: python3 -m unittest discover -s platform-gitops/tests -v   (from the repo root)
"""
import json
import subprocess
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
REPO = ROOT.parent
APPS = ("team-frontend", "team-frontend-seller", "team-frontend-admin")


def load(path: Path) -> dict:
    assert path.exists(), f"{path} does not exist"
    out = subprocess.run(["yq", "-o=json", "-I=0", ".", str(path)],
                         capture_output=True, text=True, check=True).stdout.strip()
    return json.loads(out) if out and out != "null" else {}


def base(app: str) -> dict:
    return load(ROOT / f"services/{app}.yaml")


def rendered_env(app: str, *files: str) -> dict:
    cmd = ["helm", "template", app, str(ROOT / "charts/service")]
    for f in files:
        cmd += ["-f", str(ROOT / f)]
    out = subprocess.run(cmd, capture_output=True, text=True, check=True).stdout
    for doc in out.split("\n---"):
        d = json.loads(subprocess.run(["yq", "-o=json", "-I=0", ".", "-"], input=doc,
                                      capture_output=True, text=True, check=True).stdout or "null") or {}
        if d.get("kind") == "Deployment":
            return {e["name"]: e.get("value") for e in d["spec"]["template"]["spec"]["containers"][0].get("env", [])}
    raise AssertionError(f"no Deployment rendered for {app}")


class FrontendCookieSecureManifest(unittest.TestCase):
    def test_scenario_cookie_secure_staging_sets_it_and_keeps_the_base_env(self):
        env = rendered_env("team-frontend", "services/team-frontend.yaml", "envs/staging/values.yaml",
                           "envs/staging/team-frontend.yaml")
        self.assertEqual(env.get("COOKIE_SECURE"), "true")
        for k, v in base("team-frontend")["env"].items():
            self.assertEqual(env.get(k), v, k)

    def test_scenario_cookie_secure_local_compose_leaves_it_unset_boundary(self):
        for app in APPS:
            with self.subTest(app=app):
                self.assertNotIn("COOKIE_SECURE", rendered_env(app, "envs/local.yaml", f"services/{app}.yaml"))
        for name in ("docker-compose.services.yaml", "platform-e2e/docker-compose.e2e.yaml"):
            p = REPO / name
            if p.exists():
                self.assertNotIn("COOKIE_SECURE", p.read_text(), name)


class FrontendAppsAreSeparateHosts(unittest.TestCase):
    def test_each_app_has_its_own_name_port_and_host(self):
        ports = {app: base(app)["containerPort"] for app in APPS}
        self.assertEqual(ports, {"team-frontend": 3000, "team-frontend-seller": 3001, "team-frontend-admin": 3002})
        for app in APPS:
            with self.subTest(app=app):
                self.assertEqual(base(app)["name"], app)
                self.assertEqual(base(app)["service"]["port"], ports[app])
        hosts = [base(app)["ingress"]["host"] for app in APPS]
        self.assertEqual(len(set(hosts)), len(APPS), hosts)

    def test_seller_and_admin_point_at_the_gateway_like_the_buyer(self):
        buyer = base("team-frontend")["env"]["GATEWAY_URL"]
        for app in APPS[1:]:
            with self.subTest(app=app):
                self.assertEqual(base(app)["env"]["GATEWAY_URL"], buyer)


if __name__ == "__main__":
    unittest.main()
