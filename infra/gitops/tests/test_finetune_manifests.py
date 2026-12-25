import unittest

from test_deploy_go_sdk_v1_manifests import ROOT, kustomize, of_kind, yq_json

MANIFESTS = "platform/finetune"


def pods(app):
    return [{"podSelector": {"matchLabels": {"app": app}}}]


class FinetuneManifests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.docs = kustomize(ROOT / MANIFESTS)
        (cls.cron,) = of_kind(cls.docs, "CronJob")
        cls.pod = cls.cron["spec"]["jobTemplate"]["spec"]["template"]["spec"]

    def test_cronjob_is_suspended(self):
        cron = of_kind(kustomize(ROOT / "platform/finetune"), "CronJob")[0]
        self.assertIs(cron["spec"].get("suspend"), True)

    def test_cronjob_is_weekly_non_overlapping_and_bounded(self):
        spec = self.cron["spec"]
        self.assertEqual(spec["schedule"], "0 4 * * 0")
        self.assertEqual(spec["concurrencyPolicy"], "Forbid")
        self.assertEqual(spec["jobTemplate"]["spec"]["backoffLimit"], 1)
        self.assertEqual(self.pod["restartPolicy"], "Never")

    def test_job_reads_the_tracking_server_from_its_config_map(self):
        (config,) = of_kind(self.docs, "ConfigMap")
        (container,) = self.pod["containers"]
        self.assertIn({"configMapRef": {"name": config["metadata"]["name"]}}, container["envFrom"])
        self.assertEqual(config["data"]["MLFLOW_TRACKING_URI"], "http://mlflow:5050")

    def test_argo_application_deploys_the_manifests(self):
        app = yq_json((ROOT / "apps/finetune.yaml").read_text())
        self.assertEqual(app["kind"], "Application")
        self.assertEqual(app["spec"]["source"]["path"], MANIFESTS)

    def test_job_lands_on_a_gpu_node(self):
        self.assertEqual(self.pod["nodeSelector"], {"node-pool": "gpu"})
        self.assertIn("nvidia.com/gpu", [t["key"] for t in self.pod["tolerations"]])
        self.assertEqual(str(self.pod["containers"][0]["resources"]["limits"]["nvidia.com/gpu"]), "1")

    def test_pod_is_isolated_and_unreachable(self):
        (policy,) = of_kind(self.docs, "NetworkPolicy")
        spec = policy["spec"]
        self.assertEqual(spec["podSelector"], {"matchLabels": self.cron["spec"]["jobTemplate"]["spec"]["template"]["metadata"]["labels"]})
        self.assertEqual(sorted(spec["policyTypes"]), ["Egress", "Ingress"])
        self.assertFalse(spec.get("ingress"))
        dns, *others = spec["egress"]
        self.assertEqual(dns["ports"], [{"port": 53, "protocol": "UDP"}, {"port": 53, "protocol": "TCP"}])
        self.assertEqual([peer["podSelector"] for peer in dns["to"]], [{"matchLabels": {"k8s-app": "kube-dns"}}])
        private = ["10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"]
        self.assertEqual(others, [
            {"ports": [{"port": 5050, "protocol": "TCP"}], "to": pods("mlflow")},
            {"ports": [{"port": 9000, "protocol": "TCP"}], "to": pods("minio")},
            {"ports": [{"port": 443, "protocol": "TCP"}], "to": [{"ipBlock": {"cidr": "0.0.0.0/0", "except": private}}]},
        ])
        self.assertEqual(of_kind(self.docs, "Service", "Ingress"), [])


if __name__ == "__main__":
    unittest.main()
