import unittest

from test_deploy_go_sdk_v1_manifests import ROOT, of_kind, yq_docs


class ModelserveManifests(unittest.TestCase):
    def test_network_policy_admits_only_its_clients_and_prometheus(self):
        docs = yq_docs((ROOT / "platform/modelserve/modelserve.yaml").read_text())
        found = [
            p
            for p in of_kind(docs, "NetworkPolicy")
            if p["spec"]["podSelector"].get("matchLabels") == {"app": "modelserve-router"}
        ]
        self.assertEqual(len(found), 1)
        spec = found[0]["spec"]
        self.assertIn("Ingress", spec["policyTypes"])
        peers = [p for rule in spec["ingress"] for p in rule["from"]]
        for peer in peers:
            self.assertEqual(list(peer), ["podSelector"])
        self.assertEqual(
            {p["podSelector"]["matchLabels"]["app"] for p in peers},
            {"team-ai", "team-search", "team-search-indexer", "prometheus"},
        )
        for rule in spec["ingress"]:
            self.assertEqual([(p["protocol"], p["port"]) for p in rule["ports"]], [("TCP", 8100)])


if __name__ == "__main__":
    unittest.main()
