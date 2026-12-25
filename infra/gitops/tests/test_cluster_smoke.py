import os
import re
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

from test_cluster_run_manifests import WORKSPACE, platform_docs

CLUSTER = WORKSPACE / "infra/cluster"
CONTEXT = "kind-marketplace"

KUBECTL = """#!/usr/bin/env bash
echo "$*" >> "$CALLS"
case "$*" in
  *"config get-contexts"*) echo "$FAKE_CONTEXTS" ;;
  *"config view"*) printf '%s' "$FAKE_SERVER" ;;
  *port-forward*)
    ports="${@: -1}"
    [ "${ports#*:}" != "$FAKE_BROKEN_PORT" ] || { echo "no pod" >&2; exit 1; }
    local_port="${ports%%:*}"
    echo "Forwarding from 127.0.0.1:${local_port:-5${ports#*:}} -> ${ports#*:}"
    echo $$ >> "$FORWARDS"
    exec sleep 60 ;;
esac
"""
NC = '#!/usr/bin/env bash\nexit "$FAKE_NC"\n'
PYTHON = """#!/usr/bin/env bash
echo "args=$*"
env | grep -E '^(AGORA_ENV|BASE_URL|GATEWAY_URL|QDRANT_URL|FSM_REDIS_HOST|FSM_REDIS_PORT|HEADLESS)='
exit "$FAKE_PYTEST"
"""


def alive(pid):
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    return True


class Smoke(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        for path, text in {
            "bin/kubectl": KUBECTL,
            "bin/nc": NC,
            "e2e/.venv/bin/python": PYTHON,
        }.items():
            file = self.root / path
            file.parent.mkdir(parents=True, exist_ok=True)
            file.write_text(text)
            file.chmod(0o755)
        (self.root / "infra/cluster").mkdir(parents=True)
        shutil.copy(CLUSTER / "smoke.sh", self.root / "infra/cluster/smoke.sh")
        self.calls = self.root / "calls"
        self.forwards = self.root / "forwards"
        self.calls.touch()
        self.forwards.touch()

    def smoke(self, target="local", **fake):
        env = {
            "PATH": f"{self.root / 'bin'}:{os.environ['PATH']}",
            "CALLS": str(self.calls),
            "FORWARDS": str(self.forwards),
            "FAKE_CONTEXTS": CONTEXT,
            "FAKE_SERVER": "https://127.0.0.1:6443",
            "FAKE_BROKEN_PORT": "",
            "FAKE_NC": "1",
            "FAKE_PYTEST": "0",
            **fake,
        }
        cmd = ["bash", str(self.root / "infra/cluster/smoke.sh"), target]
        return subprocess.run(cmd, env=env, capture_output=True, text=True, timeout=60)

    def assert_forwards_closed(self):
        self.assertEqual([p for p in map(int, self.forwards.read_text().split()) if alive(p)], [])

    def test_the_stores_and_the_gateway_are_forwarded_for_the_run_only(self):
        for target, namespace, site, api in (
            ("local", "marketplace", "marketplace.localtest.me", "api.localtest.me"),
            ("staging", "marketplace-staging", "marketplace-staging.localtest.me", "api.staging.localtest.me"),
        ):
            with self.subTest(target=target):
                self.calls.write_text("")
                self.forwards.write_text("")
                res = self.smoke(target)
                self.assertEqual(res.returncode, 0, res.stderr)
                lines = res.stdout.splitlines()
                self.assertIn("args=-m pytest -m smoke --slowmo 500 -q", lines)
                for line in (
                    f"AGORA_ENV=cluster-{site}",
                    f"BASE_URL=https://{site}",
                    f"GATEWAY_URL=http://{api}",
                    "QDRANT_URL=http://127.0.0.1:56333",
                    "FSM_REDIS_HOST=127.0.0.1",
                    "FSM_REDIS_PORT=56379",
                    "HEADLESS=true",
                ):
                    self.assertIn(line, lines)
                calls = self.calls.read_text()
                self.assertIn(f"-n {namespace} port-forward svc/gateway 8080:8080", calls)
                self.assertIn("-n marketplace port-forward svc/qdrant :6333", calls)
                self.assertIn("-n marketplace port-forward svc/valkey :6379", calls)
                self.assertEqual(len(self.forwards.read_text().split()), 3)
                self.assert_forwards_closed()

    def test_every_cluster_call_names_the_local_kind_context(self):
        self.smoke()
        calls = [c for c in self.calls.read_text().splitlines() if "config get-contexts" not in c]
        self.assertTrue(calls)
        self.assertEqual([c for c in calls if not c.startswith(f"--context {CONTEXT} ")], [])

    def test_another_cluster_is_refused(self):
        for fake in (
            {"FAKE_CONTEXTS": "prod"},
            {"FAKE_SERVER": "https://k8s.example.test:6443"},
            {"FAKE_SERVER": "https://127.0.0.1.example.test:6443"},
        ):
            with self.subTest(fake=fake):
                res = self.smoke(**fake)
                self.assertNotEqual(res.returncode, 0)
                self.assertNotIn("args=", res.stdout)
                self.assertNotIn("port-forward", self.calls.read_text())

    def test_a_busy_browser_port_is_refused(self):
        res = self.smoke(FAKE_NC="0")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("8080", res.stderr)
        self.assertNotIn("args=", res.stdout)

    def test_a_failed_forward_stops_the_run(self):
        res = self.smoke(FAKE_BROKEN_PORT="6379")
        self.assertNotEqual(res.returncode, 0)
        self.assertNotIn("args=", res.stdout)
        self.assert_forwards_closed()

    def test_a_red_suite_fails_the_target_and_closes_the_forwards(self):
        self.assertEqual(self.smoke(FAKE_PYTEST="1").returncode, 1)
        self.assert_forwards_closed()

    def test_both_make_targets_run_the_script(self):
        makefile = (CLUSTER / "Makefile").read_text()
        self.assertEqual(re.findall(r"smoke\.sh (\w+)", makefile), ["local", "staging"])
        self.assertNotIn("pytest", makefile)


class ForecastStore(unittest.TestCase):
    def test_analytics_reads_the_store_the_forecast_job_writes(self):
        config = next(d for d in platform_docs("ConfigMap") if d["metadata"]["name"] == "forecast-config")
        analytics = next(d for d in platform_docs("Deployment") if d["metadata"]["name"] == "analytics")
        env = {e["name"]: e.get("value") for e in analytics["spec"]["template"]["spec"]["containers"][0]["env"]}
        self.assertEqual(env.get("FORECAST_REDIS_URL"), config["data"]["REDIS_URL"])


if __name__ == "__main__":
    unittest.main()
