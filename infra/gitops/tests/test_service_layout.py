import re
import sys
import unittest

from test_deploy_go_sdk_v1_manifests import (
    APPSETS,
    DB_SERVICES,
    DEV_SERVICES,
    ROOT,
    SERVICES,
    WORKSPACE,
    appset,
    baseline,
    container,
    helm,
    jobs,
    migration_image,
    rendered_envs,
    shared_values,
    workload,
    yq_docs,
    yq_json,
)

sys.path.insert(0, str(WORKSPACE / "tools/devenv"))
from envlib import preview  # noqa: E402

NOT_DEPLOYED = {"analytics", "featurestore", "finetune", "forecast", "mlflow", "modelserve", "monitoring", "recsys", "search-indexer"}


class OneFilePerService(unittest.TestCase):
    def test_the_applicationset_serves_every_service_file(self):
        self.assertGreater(len(SERVICES), 10)
        self.assertLessEqual(set(DEV_SERVICES), set(SERVICES))
        for svc in SERVICES:
            with self.subTest(svc=svc):
                self.assertEqual(baseline(svc)["name"], svc)
                for env in rendered_envs(svc):
                    self.assertEqual(workload(helm(svc, env))["metadata"]["name"], svc)

    def test_no_applicationset_carries_inline_values_or_a_missing_file(self):
        parameters = {"dev": ["images.agora-{{.name}}", "migrate.tag", "running"], "e2e": []}
        for env, path in APPSETS.items():
            with self.subTest(env=env):
                source = next(s for s in appset(path)["spec"]["template"]["spec"]["sources"] if "helm" in s)
                self.assertEqual(source["path"], "chart")
                self.assertFalse({"values", "valuesObject"} & set(source["helm"]))
                self.assertEqual([p["name"] for p in source["helm"].get("parameters", [])], parameters[env])
                self.assertIn("$values/services/{{.name}}.yaml", source["helm"]["valueFiles"])
                for name in source["helm"]["valueFiles"]:
                    for svc in DEV_SERVICES if env == "dev" else SERVICES:
                        rel = name.replace("$values/", "").replace("{{.name}}", svc).replace("{{.path.basename}}", env)
                        self.assertTrue("{{" in rel or (ROOT / rel).is_file(), rel)

    def test_registry_tag_and_env_come_from_the_environment_file(self):
        for svc in SERVICES:
            for env in rendered_envs(svc):
                with self.subTest(svc=svc, env=env):
                    shared = shared_values(env)
                    images = [f"agora-{svc}"] + ([migration_image(svc)] if svc in DB_SERVICES else [])
                    docs = helm(svc, env, sets=[f"images.{image}=sha-1" for image in images])
                    containers = [container(workload(docs))] + [container(j) for j in jobs(docs)]
                    self.assertEqual([c["image"] for c in containers],
                                     [f"{shared['global']['registry']}/{image}:sha-1" for image in images])
                    for c in containers:
                        env_map = {e["name"]: e["value"] for e in c["env"]}
                        self.assertLessEqual(shared["global"]["env"].items(), env_map.items())

    def test_a_service_value_overrides_the_shared_env_in_the_job_and_the_container(self):
        docs = helm("order", sets=["env.KAFKA_BROKERS=other:9092"])
        for c in [container(workload(docs)), container(jobs(docs)[0])]:
            self.assertEqual([e["value"] for e in c["env"] if e["name"] == "KAFKA_BROKERS"], ["other:9092"])


class KeptManifests(unittest.TestCase):
    def test_nothing_deploys_the_ml_data_and_monitoring_folders(self):
        stores = yq_json((ROOT / "envs/dev/stores.yaml").read_text())["stores"].strip("{}").split(",")
        stores += preview.INFRA_FILES.values()
        deployed = {store.split("/")[0] for store in stores}
        self.assertIn("infra/qdrant.yaml", stores)
        folders = {p.name for p in (ROOT / "platform").iterdir() if p.is_dir() and p.name != "templates"}
        self.assertEqual(folders - deployed, NOT_DEPLOYED | {"ingress-nginx"})
        paths = set()
        for path in APPSETS.values():
            for doc in yq_docs((ROOT / path).read_text()):
                spec = doc["spec"]["template"]["spec"]
                for source in spec.get("sources") or [spec["source"]]:
                    paths.add(source.get("path"))
                    if source.get("path") == "platform":
                        listed = {p["name"]: p["value"] for p in source.get("helm", {}).get("parameters", [])}
                        self.assertIn(listed.get("stores") or source["directory"]["include"], ("{{.stores}}", "{{.infraInclude}}"))
        self.assertEqual(paths, {None, "chart", "platform"})
        readme = (ROOT / "platform/README.md").read_text()
        self.assertEqual(NOT_DEPLOYED - set(re.findall(r"`([a-z-]+)`", readme)), set())


if __name__ == "__main__":
    unittest.main()
