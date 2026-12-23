import importlib.util
import os
import re
import subprocess
import sys
import tempfile
import time
import unittest
from pathlib import Path

from test_deploy_go_sdk_v1_manifests import ROOT, of_kind, yq_docs


def docs_of(rel):
    return yq_docs((ROOT / rel).read_text())


def one(docs, kind, name):
    return next(d for d in of_kind(docs, kind) if d["metadata"]["name"] == name)


def pod_of(cron):
    return cron["spec"]["jobTemplate"]["spec"]["template"]["spec"]


def config(docs, name):
    return one(docs, "ConfigMap", name)["data"]


def minutes(schedule):
    minute, hour = schedule.split()[:2]
    return int(hour) * 60 + int(minute)


def recsys_default_paths():
    path = ROOT.parents[1] / "contexts/ai/recsys/recsys/config.py"
    spec = importlib.util.spec_from_file_location("recsys_config", path)
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return {env: default for _, env, default, _ in module._FIELDS if default.startswith("/features/")}


def mounts(pod):
    return [m for c in pod.get("initContainers", []) + pod["containers"] for m in c["volumeMounts"]]


def volume(pod, name):
    return next(v for v in pod["volumes"] if v["name"] == name)


class FeaturestoreManifests(unittest.TestCase):
    def setUp(self):
        self.fs = docs_of("platform/featurestore/featurestore.yaml")
        self.rx = docs_of("platform/recsys/cronjob.yaml")
        self.fs_cron = one(self.fs, "CronJob", "featurestore")
        self.rx_cron = one(self.rx, "CronJob", "recsys")

    def test_materialize_then_parity_then_dataset_without_overlap(self):
        pod = pod_of(self.fs_cron)
        self.assertEqual([c["args"] for c in pod["initContainers"]], [["materialize"], ["parity"]])
        self.assertEqual([c["args"] for c in pod["containers"]], [["dataset"]])
        images = {c["image"].rsplit("/", 1)[-1].split(":")[0] for c in pod["initContainers"] + pod["containers"]}
        self.assertEqual(images, {"agora-featurestore"})
        self.assertEqual(self.fs_cron["spec"]["concurrencyPolicy"], "Forbid")

    def test_featurestore_is_scheduled_before_recsys_and_synced_by_an_application(self):
        fs = self.fs_cron["spec"]["schedule"]
        self.assertLess(minutes(fs), minutes(self.rx_cron["spec"]["schedule"]))
        self.assertEqual(config(self.fs, "featurestore-config")["SCHEDULE"], fs)
        app = docs_of("apps/featurestore.yaml")[0]
        self.assertEqual(app["kind"], "Application")
        self.assertEqual(app["spec"]["source"]["path"], "platform/featurestore")

    def test_dataset_claim_is_written_by_featurestore_and_read_only_for_recsys(self):
        fs_pod, rx_pod = pod_of(self.fs_cron), pod_of(self.rx_cron)
        one(self.fs, "PersistentVolumeClaim", "featurestore-data")
        for pod in (fs_pod, rx_pod):
            self.assertEqual(
                volume(pod, "featurestore-data")["persistentVolumeClaim"]["claimName"], "featurestore-data"
            )
        for c in fs_pod["containers"]:
            mount = next(m for m in c["volumeMounts"] if m["name"] == "featurestore-data")
            self.assertEqual(mount["mountPath"], "/features")
            self.assertFalse(mount.get("readOnly"))
        self.assertEqual([v for v in rx_pod["volumes"] if "emptyDir" in v], [])
        dataset_dir = config(self.rx, "recsys-config")["DATASET_DIR"]
        for mount in mounts(rx_pod):
            self.assertIs(mount.get("readOnly"), True, mount["name"])
            self.assertTrue(dataset_dir.startswith(mount["mountPath"].rstrip("/") + "/"))
        self.assertEqual(config(self.fs, "featurestore-config")["FEATURESTORE_OFFLINE_DIR"], "/features")

    def test_recsys_config_sets_only_the_path_its_freshness_guard_reads(self):
        defaults = recsys_default_paths()
        self.assertEqual(len(defaults), 7)
        cfg = config(self.rx, "recsys-config")
        self.assertEqual({k: v for k, v in cfg.items() if k in defaults}, {"DATASET_DIR": defaults["DATASET_DIR"]})

    def test_analytics_export_claim_is_the_featurestore_read_only_input(self):
        an = docs_of("platform/analytics/consumer.yaml")
        pod = one(an, "Deployment", "analytics")["spec"]["template"]["spec"]
        c = pod["containers"][0]
        env = {e["name"]: e.get("value") for e in c["env"]}
        mount = next(m for m in c["volumeMounts"] if m["name"] == "analytics-data")
        self.assertTrue(env["PARQUET_EXPORT_PATH"].startswith(mount["mountPath"].rstrip("/") + "/"))
        self.assertEqual(volume(pod, "analytics-data")["persistentVolumeClaim"]["claimName"], "analytics-data")
        one(an, "PersistentVolumeClaim", "analytics-data")
        fs_pod = pod_of(self.fs_cron)
        input_dir = config(self.fs, "featurestore-config")["FEATURESTORE_INPUT_DIR"]
        for c in fs_pod["initContainers"] + fs_pod["containers"]:
            mount = next(m for m in c["volumeMounts"] if m["name"] == "analytics-data")
            self.assertEqual(mount["mountPath"], input_dir)
            self.assertIs(mount["readOnly"], True)
        self.assertEqual(volume(fs_pod, "analytics-data")["persistentVolumeClaim"]["claimName"], "analytics-data")

    def test_containers_are_locked_down_isolated_and_carry_no_secret(self):
        pod = pod_of(self.fs_cron)
        self.assertIs(pod["securityContext"]["runAsNonRoot"], True)
        for c in pod["initContainers"] + pod["containers"]:
            sc = c["securityContext"]
            self.assertIs(sc["allowPrivilegeEscalation"], False)
            self.assertIs(sc["readOnlyRootFilesystem"], True)
            self.assertEqual(sc["capabilities"]["drop"], ["ALL"])
            for side in ("requests", "limits"):
                self.assertLessEqual({"cpu", "memory"}, set(c["resources"][side]), c["name"])
        np = one(self.fs, "NetworkPolicy", "featurestore")["spec"]
        self.assertEqual(np["podSelector"]["matchLabels"], {"app": "featurestore"})
        self.assertIn("Ingress", np["policyTypes"])
        self.assertFalse(np.get("ingress"))
        targets = set()
        for rule in np["egress"]:
            for peer in rule["to"]:
                labels = peer.get("podSelector", {}).get("matchLabels", {})
                targets.add(labels.get("app") or labels.get("k8s-app"))
        self.assertEqual(targets, {"kube-dns", "valkey"})
        self.assertEqual(of_kind(self.fs, "Secret"), [])
        bad = [
            k
            for k, v in config(self.fs, "featurestore-config").items()
            if re.search(r"(?i)password|secret|token|key", k) or re.search(r"://[^/@\s]+:[^/@\s]+@", v)
        ]
        self.assertEqual(bad, [])


class RecsysFreshnessGuard(unittest.TestCase):
    def setUp(self):
        rx = docs_of("platform/recsys/cronjob.yaml")
        self.cfg = config(rx, "recsys-config")
        command = pod_of(one(rx, "CronJob", "recsys"))["initContainers"][0]["command"]
        self.assertEqual(command[:2], ["sh", "-c"])
        self.script = command[2]
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = Path(tmp.name)

    def guard(self, dataset_dir):
        env = {"PATH": os.environ["PATH"], **self.cfg, "DATASET_DIR": str(dataset_dir)}
        return subprocess.run(["sh", "-c", self.script], env=env, capture_output=True, text=True, timeout=30)

    def snapshot(self, age_minutes):
        d = self.tmp / "als_interactions" / "v3"
        d.mkdir(parents=True)
        f = d / "as_of=20260101T000000Z.parquet"
        f.write_bytes(b"x")
        t = time.time() - age_minutes * 60
        os.utime(f, (t, t))
        return d

    def test_absent_dataset_blocks_training(self):
        empty = self.tmp / "empty"
        empty.mkdir()
        self.assertNotEqual(self.guard(self.tmp / "missing").returncode, 0)
        self.assertNotEqual(self.guard(empty).returncode, 0)

    def test_stale_dataset_blocks_training(self):
        d = self.snapshot(int(self.cfg["MAX_DATASET_AGE_MINUTES"]) + 60)
        self.assertNotEqual(self.guard(d).returncode, 0)

    def test_fresh_dataset_passes_the_guard(self):
        res = self.guard(self.snapshot(5))
        self.assertEqual(res.returncode, 0, res.stderr)


if __name__ == "__main__":
    unittest.main()
