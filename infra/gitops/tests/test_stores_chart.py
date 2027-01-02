import json
import shlex
import subprocess
import unittest

from test_deploy_go_sdk_v1_manifests import ROOT, WORKSPACE, env_of, of_kind, yq_docs, yq_json

PLATFORM = ROOT / "platform"
MINIO = "infra/minio.yaml"
STORES = ["postgres/postgres.yaml", *sorted(f"infra/{p.name}" for p in (PLATFORM / "infra").glob("*.yaml"))]


def run(stores, running, namespace="agora-dev"):
    cmd = ["helm", "template", "stores", str(PLATFORM), "--namespace", namespace, "--set", f"stores={{{','.join(stores)}}}", "--set", f"running={running}"]
    return subprocess.run(cmd, capture_output=True, text=True)


def render(stores, running, namespace="agora-dev"):
    res = run(stores, running, namespace)
    assert res.returncode == 0, res.stderr
    return yq_docs(res.stdout)


def without_ingress(docs):
    return [d for d in docs if d["kind"] != "Ingress"]


def raw(store):
    return yq_docs((PLATFORM / store).read_text())


class StoresChart(unittest.TestCase):
    def test_running_stores_are_the_raw_manifests(self):
        self.assertIn("infra/redpanda.yaml", STORES)
        for store in STORES:
            with self.subTest(store=store):
                self.assertCountEqual(without_ingress(render([store], "true")), raw(store))

    def test_stores_that_do_not_run_keep_everything_but_pods_and_jobs(self):
        for store in STORES:
            with self.subTest(store=store):
                want = [d for d in raw(store) if d["kind"] != "Job"]
                self.assertTrue(of_kind(want, "Deployment", "StatefulSet"))
                for d in of_kind(want, "Deployment", "StatefulSet"):
                    d["spec"]["replicas"] = 0
                self.assertCountEqual(without_ingress(render([store], "false")), want)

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

    def test_only_minio_has_a_public_host_and_it_is_the_one_of_the_namespace(self):
        self.assertEqual(of_kind(render([s for s in STORES if s != MINIO], "true"), "Ingress"), [])
        for env in ("dev", "staging", "other"):
            for running in ("true", "false"):
                with self.subTest(env=env, running=running):
                    (ingress,) = of_kind(render([MINIO], running, f"agora-{env}"), "Ingress")
                    self.assertEqual(ingress["metadata"]["annotations"], {
                        "nginx.ingress.kubernetes.io/force-ssl-redirect": "true",
                        "nginx.ingress.kubernetes.io/proxy-body-size": "12m",
                        "nginx.ingress.kubernetes.io/enable-access-log": "false"})
                    (rule,) = ingress["spec"]["rules"]
                    self.assertEqual(rule["host"], f"storage.{env}.localtest.me")
                    (path,) = rule["http"]["paths"]
                    self.assertEqual(path["backend"], {"service": {"name": "minio", "port": {"number": 9000}}})

    def test_every_store_has_one_writer_a_ready_probe_and_a_memory_limit(self):
        for store in ("opensearch", "minio", "valkey", "flipt"):
            with self.subTest(store=store):
                docs = raw(f"infra/{store}.yaml")
                (claim,) = of_kind(docs, "PersistentVolumeClaim")
                (deployment,) = of_kind(docs, "Deployment")
                self.assertEqual(deployment["spec"]["strategy"]["type"], "Recreate")
                pod = deployment["spec"]["template"]["spec"]
                self.assertEqual([v["persistentVolumeClaim"]["claimName"] for v in pod["volumes"]], [claim["metadata"]["name"]])
                (container,) = pod["containers"]
                self.assertIn("readinessProbe", container)
                self.assertIn("memory", container["resources"]["limits"])

    def test_opensearch_has_the_heap_of_compose(self):
        compose = yq_json((WORKSPACE / "infra/compose/infra.yaml").read_text())["services"]["opensearch"]
        (deployment,) = of_kind(raw("infra/opensearch.yaml"), "Deployment")
        (container,) = deployment["spec"]["template"]["spec"]["containers"]
        self.assertEqual(container["image"], compose["image"])
        self.assertEqual(env_of(container)["OPENSEARCH_JAVA_OPTS"], compose["environment"]["OPENSEARCH_JAVA_OPTS"])

    def test_minio_takes_its_credentials_from_the_secret(self):
        docs = raw(MINIO)
        for doc in of_kind(docs, "Deployment", "Job"):
            (container,) = doc["spec"]["template"]["spec"]["containers"]
            self.assertEqual(container["envFrom"], [{"secretRef": {"name": "minio-credentials"}}])
        self.assertNotIn("minioadmin", (PLATFORM / MINIO).read_text())

    def test_minio_has_the_buckets_of_compose(self):
        (job,) = of_kind(raw(MINIO), "Job")
        script = job["spec"]["template"]["spec"]["containers"][0]["command"][-1].splitlines()
        self.assertEqual(script[0], "set -eu")
        compose = [yq_json((WORKSPACE / f"infra/compose/{file}.yaml").read_text())["services"][name]["entrypoint"]
                   for file, name in (("infra", "minio-init"), ("services", "kyc-minio-init"))]
        wanted = [f"mc {c}" for c in ("anonymous set none local/kyc-documents",
                                      "encrypt set sse-s3 local/kyc-documents")]
        for command in wanted:
            self.assertIn(command, " ".join(compose))
            self.assertIn(command, script)
        self.assertIn("mc anonymous set-json /tmp/read-objects.json local/listing-images", script)
        policy = json.loads(next(line for line in script if "/tmp/read-objects.json" in line and line.startswith("printf")).split("'")[3])
        self.assertEqual([(s["Action"], s["Resource"]) for s in policy["Statement"]], [(["s3:GetObject"], ["arn:aws:s3:::listing-images/*"])])

    def test_the_image_buckets_allow_only_reads(self):
        compose = yq_json((WORKSPACE / "infra/compose/infra.yaml").read_text())["services"]["minio-init"]["entrypoint"]
        (job,) = of_kind(raw(MINIO), "Job")
        scripts = {"compose": shlex.split(compose)[-1].split(";"),
                   "cluster": job["spec"]["template"]["spec"]["containers"][0]["command"][-1].splitlines()}
        for place, script in scripts.items():
            with self.subTest(place=place):
                lines = [line.strip() for line in script]
                self.assertIn("mc mb --ignore-existing local/shop-images", lines)
                self.assertIn("mc anonymous set-json /tmp/read-shop-images.json local/shop-images", lines)
                self.assertEqual([line for line in lines if line.startswith("mc anonymous") and "shop-images" in line],
                                 ["mc anonymous set-json /tmp/read-shop-images.json local/shop-images"])
                printed = next(line for line in lines if line.startswith("printf") and "/tmp/read-shop-images.json" in line)
                policy = json.loads(shlex.split(printed)[2])
                self.assertEqual([(s["Effect"], s["Action"], s["Resource"]) for s in policy["Statement"]],
                                 [("Allow", ["s3:GetObject"], ["arn:aws:s3:::shop-images/*"])])

    def test_review_pictures_are_read_by_object_and_evidence_is_private(self):
        services = {name: yq_json((WORKSPACE / f"infra/compose/{file}.yaml").read_text())["services"][name]["entrypoint"]
                    for file, name in (("infra", "minio-init"), ("services", "kyc-minio-init"))}
        (job,) = of_kind(raw(MINIO), "Job")
        cluster = [line.strip() for line in job["spec"]["template"]["spec"]["containers"][0]["command"][-1].splitlines()]
        scripts = {"compose": [line.strip() for name in services for part in shlex.split(services[name])[-1].split(";")
                               for line in part.split("&&")],
                   "cluster": cluster}
        for place, lines in scripts.items():
            with self.subTest(place=place):
                self.assertIn("mc mb --ignore-existing local/review-pictures", lines)
                self.assertEqual([line for line in lines if line.startswith("mc anonymous") and "review-pictures" in line],
                                 ["mc anonymous set-json /tmp/read-review-pictures.json local/review-pictures"])
                printed = next(line for line in lines if line.startswith("printf") and "/tmp/read-review-pictures.json" in line)
                policy = json.loads(shlex.split(printed)[2])
                self.assertEqual([(s["Effect"], s["Action"], s["Resource"]) for s in policy["Statement"]],
                                 [("Allow", ["s3:GetObject"], ["arn:aws:s3:::review-pictures/*"])])
                self.assertIn("mc mb --ignore-existing local/dispute-evidence", lines)
                self.assertEqual([line for line in lines if "dispute-evidence" in line and not line.startswith("mc mb")],
                                 ["mc anonymous set none local/dispute-evidence", "mc encrypt set sse-s3 local/dispute-evidence"])
                self.assertIn("mc mb --ignore-existing local/hidden-pictures", lines)
                self.assertEqual([line for line in lines if "hidden-pictures" in line and not line.startswith("mc mb")],
                                 ["mc anonymous set none local/hidden-pictures",
                                  "mc encrypt set sse-s3 local/hidden-pictures"])

    def test_browsers_upload_to_the_store_that_the_buyer_app_allows(self):
        compose = yq_json((WORKSPACE / "infra/compose/services.yaml").read_text())["services"]
        self.assertEqual(compose["engagement"]["environment"]["STORAGE_PUBLIC_ENDPOINT"], "http://localhost:9000")
        self.assertNotIn("NEXT_PUBLIC_MEDIA_BASE_URL", compose["buyer"]["build"]["args"])
        for env in ("dev", "staging"):
            with self.subTest(env=env):
                services = ROOT / "envs" / env / "services"
                store = yq_json((services / "engagement.yaml").read_text())["env"]["STORAGE_PUBLIC_ENDPOINT"]
                media = yq_json((services / "buyer.yaml").read_text())["build"]["NEXT_PUBLIC_MEDIA_BASE_URL"]
                self.assertTrue(media.startswith(store + "/"))
        for path in (WORKSPACE / "infra/compose/infra.yaml", PLATFORM / MINIO):
            with self.subTest(cors=path.name):
                self.assertNotIn("MINIO_API_CORS_ALLOW_ORIGIN", path.read_text())


if __name__ == "__main__":
    unittest.main()
