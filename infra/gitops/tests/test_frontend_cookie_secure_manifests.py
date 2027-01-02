"""Manifest checks for change frontend-cookie-secure, task 1.6.

stdlib unittest + `yq` (mikefarah), like the other gitops manifest tests.
Run: python3 -m unittest discover -s infra/gitops/tests -v   (from the repo root)
"""
import json
import subprocess
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
REPO = ROOT.parents[1]
APPS = ("buyer", "seller", "admin", "shipping")


def load(path: Path) -> dict:
    assert path.exists(), f"{path} does not exist"
    out = subprocess.run(["yq", "-o=json", "-I=0", ".", str(path)],
                         capture_output=True, text=True, check=True).stdout.strip()
    return json.loads(out) if out and out != "null" else {}


def base(app: str) -> dict:
    return load(ROOT / f"services/{app}.yaml")


def rendered(kind: str, app: str, *files: str) -> dict:
    cmd = ["helm", "template", app, str(ROOT / "chart")]
    for f in files:
        cmd += ["-f", str(ROOT / f)]
    out = subprocess.run(cmd, capture_output=True, text=True, check=True).stdout
    for doc in out.split("\n---"):
        d = json.loads(subprocess.run(["yq", "-o=json", "-I=0", ".", "-"], input=doc,
                                      capture_output=True, text=True, check=True).stdout or "null") or {}
        if d.get("kind") == kind:
            return d
    raise AssertionError(f"no {kind} rendered for {app}")


def rendered_env(app: str, *files: str) -> dict:
    pod = rendered("Deployment", app, *files)["spec"]["template"]["spec"]
    return {e["name"]: e.get("value") for e in pod["containers"][0].get("env", [])}


class FrontendCookieSecureManifest(unittest.TestCase):
    def test_scenario_cookie_secure_local_compose_leaves_it_unset_boundary(self):
        for app in APPS:
            with self.subTest(app=app):
                self.assertNotIn("COOKIE_SECURE", rendered_env(app, f"services/{app}.yaml", "envs/common.yaml"))
        for name in ("infra/compose/services.yaml", "e2e/compose/standing.yaml"):
            self.assertNotIn("COOKIE_SECURE", (REPO / name).read_text(), name)


def files_of(app: str, env: str) -> list[str]:
    return [f"services/{app}.yaml", "envs/common.yaml", f"envs/{env}/values.yaml", f"envs/{env}/services/{app}.yaml"]


def rendered_in(app: str, env: str) -> dict:
    return rendered_env(app, *files_of(app, env))


class PublicHosts(unittest.TestCase):
    def test_every_address_is_the_https_host_of_its_environment(self):
        for env in ("dev", "staging"):
            own = {app: load(ROOT / f"envs/{env}/services/{app}.yaml") for app in (*APPS, "gateway")}
            url = {app: f"https://{values['ingress']['host']}" for app, values in own.items()}
            media = f"https://storage.{env}.localtest.me/listing-images"
            with self.subTest(env=env):
                self.assertEqual(url, {"buyer": f"https://{env}.localtest.me", "seller": f"https://seller.{env}.localtest.me",
                                       "admin": f"https://admin.{env}.localtest.me",
                                       "shipping": f"https://shipping.{env}.localtest.me", "gateway": f"https://api.{env}.localtest.me"})
                build = {app: own[app]["build"] for app in APPS}
                for app in APPS:
                    self.assertEqual(build[app]["NEXT_PUBLIC_GATEWAY_URL"], url["buyer" if app == "buyer" else "gateway"], app)
                    self.assertEqual(rendered_in(app, env)["COOKIE_SECURE"], "true", app)
                self.assertEqual((build["buyer"]["NEXT_PUBLIC_SITE_URL"], build["buyer"]["NEXT_PUBLIC_SELLER_APP_URL"]), (url["buyer"], url["seller"]))
                self.assertEqual(build["seller"]["NEXT_PUBLIC_BUYER_APP_URL"], url["buyer"])
                self.assertEqual({build[app]["NEXT_PUBLIC_MEDIA_BASE_URL"] for app in ("buyer", "seller", "admin")}, {media})
                gateway = rendered_in("gateway", env)
                self.assertEqual(gateway["CORS_ORIGINS"].split(","), [url[app] for app in APPS])
                self.assertEqual(gateway["TRUSTED_PROXIES"].split(","), list(APPS))
                self.assertEqual(rendered_in("notification", env)["BUYER_APP_URL"], url["buyer"])
                self.assertEqual(rendered_in("verification", env)["STORAGE_PUBLIC_ENDPOINT"], f"https://storage.{env}.localtest.me")
                self.assertEqual(rendered_in("engagement", env)["STORAGE_PUBLIC_ENDPOINT"], f"https://storage.{env}.localtest.me")
                listing = rendered_in("listing", env)
                self.assertEqual((listing["STORAGE_ENDPOINT"], listing["STORAGE_USE_SSL"], listing["STORAGE_PUBLIC_BASE_URL"]),
                                 (f"storage.{env}.localtest.me", "true", media))

    def test_the_buyer_host_leads_the_calls_of_the_browser_to_the_gateway(self):
        for env in ("dev", "staging"):
            with self.subTest(env=env):
                (rule,) = rendered("Ingress", "buyer", *files_of("buyer", env))["spec"]["rules"]
                self.assertEqual(rule["host"], f"{env}.localtest.me")
                found = {p["path"]: (p["pathType"], p["backend"]["service"]["name"], p["backend"]["service"]["port"]["number"]) for p in rule["http"]["paths"]}
                self.assertEqual(found, {"/": ("Prefix", "buyer", 3000), "/api/track": ("Exact", "gateway", 8080), "/api/events/live": ("Exact", "gateway", 8080)})
                for other in ("seller", "admin", "shipping", "gateway"):
                    (rule,) = rendered("Ingress", other, *files_of(other, env))["spec"]["rules"]
                    self.assertEqual([p["path"] for p in rule["http"]["paths"]], ["/"], other)

    def test_the_hand_over_accepts_the_origin_of_its_own_host(self):
        for env in ("dev", "staging"):
            for app, key in (("buyer", "NEXT_PUBLIC_BUYER_APP_URL"), ("seller", "NEXT_PUBLIC_SELLER_APP_URL")):
                with self.subTest(env=env, app=app):
                    host = load(ROOT / f"envs/{env}/services/{app}.yaml")["ingress"]["host"]
                    self.assertEqual(rendered_in(app, env)[key], f"https://{host}")


class FrontendAppsAreSeparateHosts(unittest.TestCase):
    def test_each_app_has_its_own_name_port_and_host(self):
        ports = {app: base(app)["containerPort"] for app in APPS}
        self.assertEqual(ports, {"buyer": 3000, "seller": 3001, "admin": 3002, "shipping": 3004})
        for app in APPS:
            with self.subTest(app=app):
                self.assertEqual(base(app)["name"], app)
                self.assertEqual(base(app)["service"]["port"], ports[app])
        hosts = [base(app)["ingress"]["host"] for app in APPS]
        self.assertEqual(len(set(hosts)), len(APPS), hosts)

    def test_seller_and_admin_point_at_the_gateway_like_the_buyer(self):
        buyer = base("buyer")["env"]["GATEWAY_URL"]
        for app in APPS[1:]:
            with self.subTest(app=app):
                self.assertEqual(base(app)["env"]["GATEWAY_URL"], buyer)


if __name__ == "__main__":
    unittest.main()
