"""Manifest checks for change identity-sso-handoff, task 1.6.2 (ingress access-log redaction).

stdlib unittest + `helm` + `yq`, like the other gitops manifest tests.
Run: python3 -m unittest discover -s infra/gitops/tests -v   (from the repo root)
"""
import json
import re
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT.parents[1] / "tools/asdlc/tests"))
from test_cluster import FAKES, Plane  # noqa: E402

UPSTREAM = """printf 'kind: ConfigMap
metadata: { name: ingress-nginx-controller }
data: { allow-snippet-annotations: "false" }
---
'
"""
APPS = ("buyer", "seller")
VALUES = {"dev": ("envs/common.yaml", "envs/dev/values.yaml")}
ENVS = tuple(VALUES)


def yq_json(text: str):
    out = subprocess.run(["yq", "-o=json", "-I=0", ".", "-"], input=text,
                         capture_output=True, text=True, check=True).stdout.strip()
    return json.loads(out) if out and out != "null" else {}


def render_docs(app: str, env: str) -> list:
    files = [ROOT / "services" / f"{app}.yaml", *(ROOT / name for name in VALUES[env])]
    cmd = ["helm", "template", app, str(ROOT / "chart"), "--namespace", "agora-dev"]
    for f in files:
        cmd += ["-f", str(f)]
    res = subprocess.run(cmd, capture_output=True, text=True)
    assert res.returncode == 0, f"helm template {app} {env} failed: {res.stderr[-400:]}"
    return [yq_json(doc) for doc in re.split(r"(?m)^---\s*$", res.stdout) if doc.strip()]


def render_ingress(app: str, env: str) -> dict:
    for d in render_docs(app, env):
        if d.get("kind") == "Ingress":
            return d
    raise AssertionError(f"no Ingress rendered for {app} {env}")


def config_text(app: str, env: str) -> str:
    parts = []
    for d in render_docs(app, env):
        if d.get("kind") == "Ingress":
            parts.append(redaction_text(d))
        elif d.get("kind") == "ConfigMap":
            parts.extend(str(v) for v in (d.get("data") or {}).values())
    return "\n".join(parts)


def controller_http_snippet() -> str:
    values = yq_json((ROOT / "platform/ingress-nginx/values.yaml").read_text())
    return str(((values.get("controller") or {}).get("config") or {}).get("http-snippet") or "")


def log_directives(text: str) -> list:
    return [ln for ln in text.splitlines() if re.search(r"\b(access_log|log_format)\b|log-format", ln)]


def redactor(text: str):
    cond = re.search(r'if\s*\(\s*\$request_uri\s*~\s*"([^"]+)"\s*\)', text)
    repl = re.search(r'set\s+\$handoff_log_uri\s+"([^"]+)"\s*;', text)
    assert cond and repl, "no `if ($request_uri ~ \"...\")` + `set $handoff_log_uri \"...\"` pair in rendered config"
    pattern = re.compile(cond.group(1))
    template = re.sub(r"\$(\d)", r"\\g<\1>", repl.group(1))

    def apply(uri: str) -> str:
        m = pattern.search(uri)
        return m.expand(template) if m else uri
    return apply


def redaction_text(ingress: dict) -> str:
    ann = (ingress.get("metadata") or {}).get("annotations") or {}
    return "\n".join(str(v) for v in ann.values())


class HandoffLogRedactionChecks:
    def test_scenario_code_redacted_in_access_logs_ingress_names_handoff_code(self):
        for env in ENVS:
            with self.subTest(env=env):
                text = redaction_text(render_ingress(self.APP, env))
                self.assertIn("/auth/handoff", text)
                self.assertIn("code=REDACTED", text)

    def test_scenario_rejected_hand_off_request_is_still_redacted_not_status_gated(self):
        for env in ENVS:
            with self.subTest(env=env):
                text = redaction_text(render_ingress(self.APP, env))
                self.assertIn("code=REDACTED", text)
                self.assertNotIn("$status", text)
                self.assertNotIn("$upstream_status", text)

    def test_scenario_anonymous_request_is_redacted_without_a_session(self):
        for env in ENVS:
            with self.subTest(env=env):
                text = redaction_text(render_ingress(self.APP, env))
                self.assertIn("code=REDACTED", text)
                for session_var in ("$cookie_", "$http_cookie", "$http_authorization"):
                    self.assertNotIn(session_var, text)

    def test_scenario_other_query_parameters_keep_their_value_only_code_is_masked(self):
        for env in ENVS:
            with self.subTest(env=env):
                text = redaction_text(render_ingress(self.APP, env))
                masked = set(re.findall(r"(?:\$\d)?([A-Za-z0-9_]+)=REDACTED", text))
                self.assertEqual(masked, {"code"})


    def test_scenario_code_redacted_in_access_logs_variable_is_written_to_the_access_log(self):
        formats = [ln for ln in log_directives(controller_http_snippet()) if "log_format" in ln]
        named = [re.search(r"log_format\s+(\S+)", ln).group(1) for ln in formats if "$handoff_log_uri" in ln]
        self.assertTrue(named, f"controller http-snippet has no log_format using $handoff_log_uri: {formats}")
        for env in ENVS:
            with self.subTest(env=env):
                lines = log_directives(config_text(self.APP, env))
                used = [ln for ln in lines if "access_log" in ln and any(n in ln.replace(";", " ").split() for n in named)]
                self.assertTrue(used, f"ingress has no access_log using {named}: {lines}")

    def test_scenario_code_redacted_in_access_logs_raw_request_is_not_logged(self):
        for ln in log_directives(controller_http_snippet()):
            self.assertIsNone(re.search(r"\$request(_uri)?\b", ln), ln)
        for env in ENVS:
            with self.subTest(env=env):
                for ln in log_directives(config_text(self.APP, env)):
                    self.assertIsNone(re.search(r"\$request(_uri)?\b", ln), ln)

    def test_scenario_code_redacted_in_access_logs_first_middle_last_and_only_parameter(self):
        for env in ENVS:
            with self.subTest(env=env):
                r = redactor(config_text(self.APP, env))
                cases = {
                    "/auth/handoff?code=SECRET": "/auth/handoff?code=REDACTED",
                    "/auth/handoff?code=SECRET&next=%2Fdash&state=abc": "/auth/handoff?code=REDACTED&next=%2Fdash&state=abc",
                    "/auth/handoff?next=%2Fdash&code=SECRET&state=abc": "/auth/handoff?next=%2Fdash&code=REDACTED&state=abc",
                    "/auth/handoff?next=%2Fdash&state=abc&code=SECRET": "/auth/handoff?next=%2Fdash&state=abc&code=REDACTED",
                }
                for raw, want in cases.items():
                    self.assertEqual(r(raw), want)
                    self.assertNotIn("SECRET", r(raw))

    def test_scenario_other_query_parameters_keep_their_value_regex_leaves_them_intact(self):
        for env in ENVS:
            with self.subTest(env=env):
                r = redactor(config_text(self.APP, env))
                untouched = [
                    "/auth/handoff",
                    "/auth/handoff?next=%2Fdash&state=abc",
                    "/auth/handoff?xcode=keep&state=abc",
                    "/auth/handoff?a=1&xcode=keep",
                    "/auth/handoff?postcode=keep",
                    "/products?code=PUBLIC&page=2",
                    "/other/auth/handoff?code=PUBLIC",
                ]
                for uri in untouched:
                    self.assertEqual(r(uri), uri)

    def test_scenario_rejected_and_anonymous_requests_are_redacted_by_uri_alone(self):
        for env in ENVS:
            with self.subTest(env=env):
                r = redactor(config_text(self.APP, env))
                self.assertEqual(r("/auth/handoff?code=BAD&error=access_denied"),
                                 "/auth/handoff?code=REDACTED&error=access_denied")
                self.assertEqual(r("/auth/handoff?code="), "/auth/handoff?code=REDACTED")


    def test_scenario_code_redacted_in_access_logs_encoded_repeated_and_slash_forms(self):
        for env in ENVS:
            with self.subTest(env=env):
                r = redactor(config_text(self.APP, env))
                secrets = [
                    "/auth/handoff?c%6fde=SECRET",
                    "/auth/handoff?c%6Fde=SECRET",
                    "/auth/handoff?%63%6f%64%65=SECRET",
                    "/auth/handoff?next=%2Fdash&c%6fde=SECRET&state=abc",
                    "/auth/handoff?code=SECRET&code=SECRET",
                    "/auth/handoff?code=SECRET&next=%2Fdash&code=SECRET",
                    "/auth/handoff/?code=SECRET",
                    "/auth/handoff/?c%6fde=SECRET&next=%2Fdash",
                ]
                for raw in secrets:
                    self.assertNotIn("SECRET", r(raw), raw)

    def test_scenario_rejected_hand_off_request_is_still_redacted_undecodable_key(self):
        for env in ENVS:
            with self.subTest(env=env):
                r = redactor(config_text(self.APP, env))
                for raw in ("/auth/handoff?%E0%A4%A=1&code=SECRET",
                            "/auth/handoff?code=SECRET&%E0%A4%A=1"):
                    self.assertNotIn("SECRET", r(raw), raw)

    def test_scenario_other_query_parameters_keep_their_value_encoded_lookalikes(self):
        for env in ENVS:
            with self.subTest(env=env):
                r = redactor(config_text(self.APP, env))
                for uri in ("/auth/handoff?xc%6fde=keep&state=abc",
                            "/auth/handoff?next=%2Fdash&state=abc"):
                    self.assertEqual(r(uri), uri)


class NginxLoadsTheRedaction(unittest.TestCase):
    def snippets(self):
        configmap = yq_json((ROOT / "platform/ingress-nginx/configmap.yaml").read_text())
        return {"configmap.yaml": configmap["data"]["http-snippet"], "values.yaml": controller_http_snippet()}

    def test_the_log_format_variable_exists_without_any_ingress(self):
        for name, text in self.snippets().items():
            with self.subTest(file=name):
                declared = re.search(r'map\s+\S+\s+\$handoff_log_uri\s*\{\s*default\s+"-";\s*\}', text)
                self.assertTrue(declared, "$handoff_log_uri is used but not declared")
                self.assertLess(declared.start(), text.index("log_format"))

    def test_the_referer_is_logged_without_its_query(self):
        for text in self.snippets().values():
            self.assertNotIn('"$http_referer"', text)
            pattern = re.search(r'map \$http_referer \$handoff_log_referer \{[^}]*"~([^"]+)" \$handoff_ref;', text)[1].replace("?<", "?P<")
            self.assertEqual(re.match(pattern, "https://x/auth/handoff?code=SECRET&next=a")["handoff_ref"], "https://x/auth/handoff")

    def test_captures_use_the_syntax_nginx_knows(self):
        for app in APPS:
            for env in ENVS:
                with self.subTest(app=app, env=env):
                    self.assertNotRegex(redaction_text(render_ingress(app, env)), r"\$\{\d")


class TheClusterInstallsTheRedaction(unittest.TestCase):
    def test_the_controller_gets_the_snippets_in_the_same_apply(self):
        wanted = yq_json((ROOT / "platform/ingress-nginx/configmap.yaml").read_text())["data"]
        with tempfile.TemporaryDirectory() as tmp:
            plane = Plane(Path(tmp))
            (plane.folder / "bin/curl").write_text(f"#!/usr/bin/env bash\n{UPSTREAM}{FAKES['curl']}")
            plane.node("running")
            runs = []
            for _ in range(2):
                done = plane.start()
                self.assertEqual(done.returncode, 0, done.stderr)
                applied = plane.folder / "applied"
                runs.append(applied.read_text())
                applied.write_text("")
        self.assertEqual(runs[0], runs[1])
        docs = [yq_json(doc) for doc in re.split(r"(?m)^---\s*$", runs[0]) if doc.strip()]
        config = [d["data"] for d in docs if d.get("metadata", {}).get("name") == "ingress-nginx-controller"]
        self.assertEqual(config, [wanted])
        (controller,) = [d for d in docs if d["kind"] == "Deployment"]
        self.assertEqual(controller["spec"]["template"]["spec"]["containers"][0]["args"],
                         ["/controller", "--default-ssl-certificate=ingress-nginx/default-certificate"])


class BuyerHandoffLogRedaction(HandoffLogRedactionChecks, unittest.TestCase):
    APP = "buyer"


class SellerHandoffLogRedaction(HandoffLogRedactionChecks, unittest.TestCase):
    APP = "seller"


if __name__ == "__main__":
    unittest.main()
