import unittest

from test_cluster_run_manifests import platform_docs
from test_deploy_go_sdk_v1_manifests import ROOT, kustomize, of_kind


class ForecastManifests(unittest.TestCase):
    def setUp(self):
        self.docs = kustomize(ROOT / "platform/forecast")

    def test_cronjob_runs_after_the_export_locked_down_on_a_read_only_volume(self):
        cron = of_kind(self.docs, "CronJob")[0]
        self.assertEqual(cron["spec"]["schedule"], "45 2 * * *")
        self.assertEqual(cron["spec"]["concurrencyPolicy"], "Forbid")
        pod = cron["spec"]["jobTemplate"]["spec"]["template"]["spec"]
        self.assertIs(pod["securityContext"]["runAsNonRoot"], True)
        c = pod["containers"][0]
        self.assertIs(c["securityContext"]["readOnlyRootFilesystem"], True)
        mount = next(m for m in c["volumeMounts"] if m["name"] == "analytics-data")
        self.assertIs(mount["readOnly"], True)
        volume = next(v for v in pod["volumes"] if v["name"] == "analytics-data")
        self.assertIs(volume["persistentVolumeClaim"]["readOnly"], True)

    def test_network_policy_allows_no_ingress_and_only_dns_and_valkey_egress(self):
        spec = of_kind(self.docs, "NetworkPolicy")[0]["spec"]
        self.assertEqual(spec["podSelector"]["matchLabels"], {"app": "forecast"})
        self.assertEqual(sorted(spec["policyTypes"]), ["Egress", "Ingress"])
        self.assertFalse(spec.get("ingress"))
        egress = set()
        for rule in spec["egress"]:
            for peer in rule["to"]:
                labels = peer["podSelector"]["matchLabels"]
                target = labels.get("app") or labels.get("k8s-app")
                egress |= {(target, p["port"]) for p in rule["ports"]}
        self.assertEqual(egress, {("kube-dns", 53), ("valkey", 6379)})

    def test_analytics_reads_the_store_the_forecast_job_writes(self):
        config = next(d for d in platform_docs("ConfigMap") if d["metadata"]["name"] == "forecast-config")
        analytics = next(d for d in platform_docs("Deployment") if d["metadata"]["name"] == "analytics")
        env = {e["name"]: e.get("value") for e in analytics["spec"]["template"]["spec"]["containers"][0]["env"]}
        self.assertEqual(env.get("FORECAST_REDIS_URL"), config["data"]["REDIS_URL"])


if __name__ == "__main__":
    unittest.main()
