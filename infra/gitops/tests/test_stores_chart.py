import subprocess
import unittest

from test_deploy_go_sdk_v1_manifests import ROOT, of_kind, yq_docs

PLATFORM = ROOT / "platform"
STORES = ["postgres/postgres.yaml", *sorted(f"infra/{p.name}" for p in (PLATFORM / "infra").glob("*.yaml"))]


def run(stores, running):
    cmd = ["helm", "template", "stores", str(PLATFORM), "--set", f"stores={{{','.join(stores)}}}", "--set", f"running={running}"]
    return subprocess.run(cmd, capture_output=True, text=True)


def render(stores, running):
    res = run(stores, running)
    assert res.returncode == 0, res.stderr
    return yq_docs(res.stdout)


def raw(store):
    return yq_docs((PLATFORM / store).read_text())


class StoresChart(unittest.TestCase):
    def test_running_stores_are_the_raw_manifests(self):
        self.assertIn("infra/redpanda.yaml", STORES)
        for store in STORES:
            with self.subTest(store=store):
                self.assertCountEqual(render([store], "true"), raw(store))

    def test_stores_that_do_not_run_keep_everything_but_pods_and_jobs(self):
        for store in STORES:
            with self.subTest(store=store):
                want = [d for d in raw(store) if d["kind"] != "Job"]
                self.assertTrue(of_kind(want, "Deployment", "StatefulSet"))
                for d in of_kind(want, "Deployment", "StatefulSet"):
                    d["spec"]["replicas"] = 0
                self.assertCountEqual(render([store], "false"), want)

    def test_an_unknown_store_is_refused(self):
        res = run(["postgres/postgres.yaml", "infra/oracle.yaml"], "true")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("infra/oracle.yaml", res.stderr)

    def test_postgres_keeps_its_data_on_a_claim(self):
        docs = raw("postgres/postgres.yaml")
        spec = of_kind(docs, "Deployment")[0]["spec"]
        self.assertEqual(spec["strategy"]["type"], "Recreate")
        pod = spec["template"]["spec"]
        name = next(m["name"] for m in pod["containers"][0]["volumeMounts"] if m["mountPath"] == "/var/lib/postgresql/data")
        claim = next(v for v in pod["volumes"] if v["name"] == name)["persistentVolumeClaim"]["claimName"]
        self.assertEqual([c["metadata"]["name"] for c in of_kind(docs, "PersistentVolumeClaim")], [claim])


if __name__ == "__main__":
    unittest.main()
