import re
import unittest

from test_deploy_go_sdk_v1_manifests import (
    ROOT,
    argo_inline,
    container,
    env_of,
    helm,
    of_kind,
    workload,
    yq_docs,
)

WORKSPACE = ROOT.parent
DNS = ("kube-dns", (53, 53))


def docs_of(rel):
    return yq_docs((ROOT / rel).read_text())


def one(docs, kind, name):
    return next(d for d in of_kind(docs, kind) if d["metadata"]["name"] == name)


def services():
    found = {}
    for path in (ROOT / "platform").rglob("*.yaml"):
        for doc in of_kind(yq_docs(path.read_text()), "Service"):
            found[doc["metadata"]["name"]] = {p["port"] for p in doc["spec"]["ports"]}
    return found


def applications():
    for path in sorted((ROOT / "argocd/apps").glob("*.yaml")):
        yield from of_kind(yq_docs(path.read_text()), "Application")


def egress(policy):
    found = set()
    for rule in policy["spec"]["egress"]:
        ports = tuple(sorted(p["port"] for p in rule["ports"]))
        for peer in rule["to"]:
            labels = peer["podSelector"]["matchLabels"]
            found.add((labels.get("app") or labels.get("k8s-app"), ports))
    return found


class Qdrant(unittest.TestCase):
    def setUp(self):
        self.docs = docs_of("platform/infra/qdrant.yaml")
        self.sts = one(self.docs, "StatefulSet", "qdrant")

    def test_qdrant_image_tag_equals_compose(self):
        compose = yq_docs((WORKSPACE / "platform-core/infra/docker-compose.yaml").read_text())[0]
        image = self.sts["spec"]["template"]["spec"]["containers"][0]["image"]
        self.assertEqual(image, compose["services"]["qdrant"]["image"])
        self.assertRegex(image, r"^qdrant/qdrant:(?!latest$).+$")

    def test_qdrant_is_persistent_and_hardened(self):
        pod = self.sts["spec"]["template"]["spec"]
        c = pod["containers"][0]
        claims = {t["metadata"]["name"] for t in self.sts["spec"]["volumeClaimTemplates"]}
        storage = [m["name"] for m in c["volumeMounts"] if m["mountPath"] == "/qdrant/storage"]
        self.assertEqual(len(storage), 1)
        self.assertIn(storage[0], claims)
        for side in ("requests", "limits"):
            self.assertLessEqual({"cpu", "memory"}, set(c["resources"][side]))
        self.assertIs(pod["securityContext"]["runAsNonRoot"], True)
        self.assertNotEqual(pod["securityContext"]["runAsUser"], 0)
        self.assertIs(c["securityContext"]["readOnlyRootFilesystem"], True)
        self.assertIs(c["securityContext"]["allowPrivilegeEscalation"], False)
        self.assertEqual(c["securityContext"]["capabilities"]["drop"], ["ALL"])
        svc = one(self.docs, "Service", "qdrant")
        self.assertEqual({p["port"] for p in svc["spec"]["ports"]}, {6333, 6334})
        self.assertEqual(svc["spec"]["selector"], self.sts["spec"]["selector"]["matchLabels"])

    def test_qdrant_admits_only_its_recommendation_clients(self):
        spec = one(self.docs, "NetworkPolicy", "qdrant-isolation")["spec"]
        self.assertEqual(spec["podSelector"]["matchLabels"], {"app": "qdrant"})
        self.assertIn("Ingress", spec["policyTypes"])
        peers = [p for rule in spec["ingress"] for p in rule["from"]]
        for peer in peers:
            self.assertEqual(list(peer), ["podSelector"])
        self.assertEqual({p["podSelector"]["matchLabels"]["app"] for p in peers}, {"team-ai", "platform-recsys"})


class TeamAiStores(unittest.TestCase):
    def test_team_ai_env_points_at_the_cluster_stores_the_jobs_write(self):
        env = env_of(container(workload(helm("team-ai"))))
        recsys = one(docs_of("platform/recsys/cronjob.yaml"), "ConfigMap", "recsys-config")["data"]
        fs = one(docs_of("platform/featurestore/featurestore.yaml"), "ConfigMap", "featurestore-config")["data"]
        cluster = services()
        qdrant = re.fullmatch(r"http://qdrant:(\d+)", env["RECS_QDRANT_URL"])
        self.assertIn(int(qdrant[1]), cluster["qdrant"])
        self.assertEqual(env["RECS_QDRANT_COLLECTION"], recsys["QDRANT_ITEM_COLLECTION"])
        for key, db in (("RECS_FEATURESTORE_REDIS_URL", 2), ("RECS_NEARLINE_REDIS_URL", 0)):
            self.assertRegex(env[key], rf"^redis://valkey:\d+/{db}$", key)
        self.assertIn("valkey", cluster)
        self.assertEqual(env["RECS_FEATURESTORE_REDIS_URL"], fs["FEATURESTORE_REDIS_URL"])
        self.assertEqual(env["RECS_CACHE_PREFIX"], recsys["RECS_CACHE_PREFIX"])
        self.assertEqual(env["RECS_CACHE_SCHEMA_VERSION"], recsys["RECS_SCHEMA_VERSION"])
        self.assertEqual(env["REDIS_HOST"], "valkey")
        self.assertEqual(recsys["REDIS_HOST"], "valkey")
        self.assertEqual([k for k, v in env.items() if re.search("PASSWORD|TOKEN|SECRET|API_KEY", k) and v], [])
        inline = {k: str(v) for k, v in argo_inline("team-ai")["env"].items()}
        drift = [k for k, v in env.items() if k.startswith(("RECS_", "REDIS_")) and inline.get(k) != v]
        self.assertEqual(drift, [])


class Nearline(unittest.TestCase):
    def test_nearline_consumer_is_wired_to_the_cluster_brokers(self):
        docs = docs_of("platform/recsys/nearline.yaml")
        dep = one(docs, "Deployment", "platform-recsys-nearline")
        self.assertEqual(dep["spec"]["replicas"], 1)
        pod = dep["spec"]["template"]["spec"]
        c = pod["containers"][0]
        self.assertEqual(c["command"], ["python", "-m", "recsys.nearline"])
        self.assertEqual(c["image"].rsplit("/", 1)[-1].split(":")[0], "platform-recsys")
        self.assertEqual(c["envFrom"], [{"configMapRef": {"name": "recsys-nearline-config"}}])
        env = dict(one(docs, "ConfigMap", "recsys-nearline-config")["data"])
        env.update(env_of(c))
        cluster = services()
        broker, _, port = env["KAFKA_BROKERS"].partition(":")
        self.assertEqual(broker, "redpanda")
        self.assertIn(int(port), cluster["redpanda"])
        self.assertEqual(env["KAFKA_ANALYTICS_TOPIC"], "analytics.events")
        self.assertEqual(env["REDIS_HOST"], "valkey")
        self.assertIn("valkey", cluster)
        self.assertEqual(env.get("REDIS_DATABASE", "0"), "0")
        self.assertLessEqual({"cpu", "memory"}, set(c["resources"]["requests"]))
        self.assertTrue(c["resources"]["limits"])
        self.assertIs(pod["securityContext"]["runAsNonRoot"], True)
        self.assertIs(c["securityContext"]["readOnlyRootFilesystem"], True)
        self.assertEqual([e for e in c.get("env", []) if "secretKeyRef" in e.get("valueFrom", {})], [])
        self.assertEqual([k for k, v in env.items() if re.search("PASSWORD|TOKEN|SECRET", k) and v], [])

    def test_recsys_and_nearline_reach_only_dns_and_their_stores(self):
        cases = (
            (
                "platform/recsys/cronjob.yaml",
                "platform-recsys",
                {("qdrant", (6333, 6334)), ("valkey", (6379,)), ("mlflow", (5050,))},
            ),
            ("platform/recsys/nearline.yaml", "platform-recsys-nearline", {("redpanda", (9092,)), ("valkey", (6379,))}),
        )
        for rel, app, stores in cases:
            with self.subTest(app=app):
                policy = one(docs_of(rel), "NetworkPolicy", app)
                spec = policy["spec"]
                self.assertEqual(spec["podSelector"]["matchLabels"], {"app": app})
                self.assertEqual(sorted(spec["policyTypes"]), ["Egress", "Ingress"])
                self.assertFalse(spec.get("ingress"))
                self.assertEqual(egress(policy), {DNS, *stores})
        cron = one(docs_of("platform/recsys/cronjob.yaml"), "CronJob", "platform-recsys")
        self.assertEqual(
            cron["spec"]["jobTemplate"]["spec"]["template"]["metadata"]["labels"]["app"], "platform-recsys"
        )


class Delivery(unittest.TestCase):
    def test_recommendation_images_are_on_the_push_list(self):
        rows = (WORKSPACE / "deploy/images/services.map").read_text().splitlines()
        push = {row.split()[0]: row.split()[2] for row in rows if row.strip() and not row.lstrip().startswith("#")}
        self.assertEqual(push.get("platform-featurestore"), "platform-featurestore:local")
        self.assertEqual(push.get("platform-recsys"), "platform-recsys:local")
        values = docs_of("envs/local/values.yaml")[0]["images"]
        self.assertLessEqual({"platform-featurestore", "platform-recsys"}, set(values))
        used = set()
        for rel in (
            "platform/recsys/cronjob.yaml",
            "platform/recsys/nearline.yaml",
            "platform/featurestore/featurestore.yaml",
        ):
            used |= set(re.findall(r"localhost:5001/([a-z0-9-]+)", (ROOT / rel).read_text()))
        self.assertEqual(used, {"platform-recsys", "platform-featurestore"})

    def test_qdrant_and_nearline_are_synced_by_an_application(self):
        for rel in ("platform/infra/qdrant.yaml", "platform/recsys/nearline.yaml"):
            with self.subTest(manifest=rel):
                self.assertTrue((ROOT / rel).is_file())
                parent = rel.rsplit("/", 1)[0]
                syncing = []
                for app in applications():
                    source = app["spec"].get("source", {})
                    paths = {s.get("path") for s in [source, *app["spec"].get("sources", [])]}
                    if parent in paths and (
                        (source.get("directory") or {}).get("recurse")
                        or (ROOT / parent / "kustomization.yaml").is_file()
                    ):
                        syncing.append(app["metadata"]["name"])
                self.assertTrue(syncing)


if __name__ == "__main__":
    unittest.main()
