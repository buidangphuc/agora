import unittest

from test_deploy_go_sdk_v1_manifests import (
    APPSETS,
    ROOT,
    SERVICES,
    appset,
    baseline,
    container,
    helm,
    jobs,
    local_services,
    of_kind,
    rendered_envs,
    staging_services,
    workload,
    yq_docs,
    yq_json,
)

NOT_DEPLOYED = {"team-frontend-seller", "team-frontend-admin"}


class OneFilePerService(unittest.TestCase):
    def test_the_applicationset_serves_every_service_file(self):
        self.assertGreater(len(SERVICES), 10)
        self.assertEqual(set(SERVICES) - set(local_services()), NOT_DEPLOYED)
        for svc in SERVICES:
            with self.subTest(svc=svc):
                self.assertEqual(baseline(svc)["name"], svc)
        for path in (ROOT / "argocd/apps").glob("*.yaml"):
            for app in of_kind(yq_docs(path.read_text()), "Application"):
                spec = app["spec"]
                paths = [s.get("path") for s in [spec.get("source") or {}, *spec.get("sources", [])]]
                self.assertNotIn("charts/service", paths, path.name)

    def test_no_applicationset_carries_inline_values_or_a_missing_file(self):
        for env, path in APPSETS.items():
            with self.subTest(env=env):
                source = next(s for s in appset(path)["spec"]["template"]["spec"]["sources"] if "helm" in s)
                self.assertEqual(source["path"], "charts/service")
                self.assertFalse({"values", "valuesObject", "parameters"} & set(source["helm"]))
                self.assertIn("$values/services/{{.name}}.yaml", source["helm"]["valueFiles"])
                for name in source["helm"]["valueFiles"]:
                    for svc in staging_services() if env == "staging" else local_services():
                        rel = name.replace("$values/", "").replace("{{.name}}", svc)
                        self.assertTrue("{{" in rel or (ROOT / rel).is_file(), rel)

    def test_registry_tag_and_env_come_from_the_environment_file(self):
        for svc in local_services():
            for env, path in (("local", "envs/local.yaml"), ("staging", "envs/staging/values.yaml")):
                if env not in rendered_envs(svc):
                    continue
                with self.subTest(svc=svc, env=env):
                    shared = yq_json((ROOT / path).read_text())
                    docs = helm(svc, env)
                    want = f"{shared['global']['registry']}/{svc}:{shared['images'][svc]}"
                    for c in [container(workload(docs))] + [container(j) for j in jobs(docs)]:
                        self.assertEqual(c["image"], want)
                        env_map = {e["name"]: e["value"] for e in c["env"]}
                        self.assertLessEqual(shared["global"]["env"].items(), env_map.items())

    def test_a_service_value_overrides_the_shared_env_in_the_job_and_the_container(self):
        docs = helm("team-order", sets=["env.KAFKA_BROKERS=other:9092"])
        for c in [container(workload(docs)), container(jobs(docs)[0])]:
            self.assertEqual([e["value"] for e in c["env"] if e["name"] == "KAFKA_BROKERS"], ["other:9092"])


class Canary(unittest.TestCase):
    def test_only_the_staging_gateway_is_a_rollout(self):
        for svc in local_services():
            for env in rendered_envs(svc):
                with self.subTest(svc=svc, env=env):
                    docs = helm(svc, env)
                    want = "Rollout" if (svc, env) == ("team-gateway", "staging") else "Deployment"
                    self.assertEqual(workload(docs)["kind"], want)
                    self.assertEqual(len(of_kind(docs, "AnalysisTemplate")), int(want == "Rollout"))

    def test_the_rollouts_controller_is_declared_before_the_services(self):
        app = yq_docs((ROOT / "argocd/apps/argo-rollouts.yaml").read_text())[0]
        wave = "argocd.argoproj.io/sync-wave"
        for path in (APPSETS["local"], APPSETS["staging"]):
            services = appset(path)["metadata"].get("annotations", {}).get(wave, "0")
            self.assertLess(int(app["metadata"]["annotations"][wave]), int(services), path)
        self.assertIn("argo-rollouts", str(app["spec"]["source"]))
        self.assertRegex((ROOT / "argocd/apps/argo-rollouts.yaml").read_text(), r"(?s)crds:\s*\n\s*install: true|installCRDs: true")


if __name__ == "__main__":
    unittest.main()
