import unittest

from test_deploy_go_sdk_v1_manifests import ROOT, kustomize, of_kind


class FinetuneManifests(unittest.TestCase):
    def test_cronjob_is_suspended(self):
        cron = of_kind(kustomize(ROOT / "platform/finetune"), "CronJob")[0]
        self.assertIs(cron["spec"].get("suspend"), True)


if __name__ == "__main__":
    unittest.main()
