"""Static manifest checks: the synchronous calls of units.yaml are open in the network policies.

Every service that reads UPSTREAM_AUDIT_ADDR points at team-audit (audited admin mutations fail closed
when it is unset), and the NetworkPolicy of a called service (ADR-0010) admits every declared caller.
Run: python3 -m unittest discover -s platform-gitops/tests -v   (from the repo root)
"""
import re
import subprocess
import unittest

from test_deploy_go_sdk_v1_manifests import ROOT, SERVICES, UNIT_MAP, WORKSPACE, baseline, of_kind, yq_docs, yq_json

AUDIT_ADDR = "team-audit:50066"
AUDIT_READ = re.compile(r'env:"UPSTREAM_AUDIT_ADDR"|Getenv\("UPSTREAM_AUDIT_ADDR"\)|config\.Audit\b')
OTHER_NAMESPACE = {"platform-langfuse"}
POD_LABEL = {("team-search", "team-ai"): "team-search-indexer"}


def audit_callers() -> set:
    callers = set()
    for cfg in WORKSPACE.glob("team-*/internal/config/config.go"):
        if AUDIT_READ.search(cfg.read_text()):
            callers.add(cfg.parents[2].name)
    return callers


def allow_from(values: dict) -> list:
    return (values.get("networkPolicy") or {}).get("allowFrom") or []


def declared_callers() -> dict:
    callers = {}
    for caller, unit in yq_json(UNIT_MAP.read_text())["units"].items():
        for target in unit.get("calls") or {}:
            if target in SERVICES and caller not in OTHER_NAMESPACE:
                callers.setdefault(target, set()).add(POD_LABEL.get((caller, target), caller))
    return callers


def render_policies(svc: str, *extra: str) -> list:
    out = subprocess.run(["helm", "template", svc, str(ROOT / "charts/service"),
                          "-f", str(ROOT / "services" / f"{svc}.yaml"), *extra],
                         capture_output=True, text=True, check=True).stdout
    return of_kind(yq_docs(out), "NetworkPolicy")


class AuditWiring(unittest.TestCase):
    def test_config_scan_and_context_map_name_the_same_audit_callers(self):
        self.assertEqual(audit_callers(), declared_callers()["team-audit"])

    def test_every_audit_caller_sets_upstream_audit_addr(self):
        for svc in sorted(audit_callers()):
            with self.subTest(svc=svc):
                self.assertEqual((baseline(svc).get("env") or {}).get("UPSTREAM_AUDIT_ADDR"), AUDIT_ADDR)


class SyncGrpcPeers(unittest.TestCase):
    def test_every_declared_caller_is_admitted(self):
        callers = declared_callers()
        guarded = [s for s in SERVICES if (baseline(s).get("networkPolicy") or {})]
        for svc in set(callers) - set(guarded):
            self.assertTrue(baseline(svc)["ingress"]["enabled"], f"{svc} is called but has neither a policy nor an ingress")
        for svc in guarded:
            with self.subTest(svc=svc):
                missing = callers[svc] - set(allow_from(baseline(svc)))
                self.assertFalse(missing, f"{svc} allowFrom lacks {sorted(missing)}")

    def test_the_environment_switch_turns_the_policies_on_and_off(self):
        for svc in SERVICES:
            allowed = allow_from(baseline(svc))
            if not allowed:
                continue
            with self.subTest(svc=svc):
                found = render_policies(svc, "--set", "networkPolicy.enabled=true")
                self.assertEqual(len(found), 1)
                peers = [p["podSelector"]["matchLabels"]["app"] for r in found[0]["spec"]["ingress"] for p in r["from"]]
                self.assertEqual(peers, allowed)
                self.assertEqual(render_policies(svc, "-f", str(ROOT / "envs/e2e.yaml")), [])

    def test_team_ai_renders_exactly_its_ingress_allow_list(self):
        found = render_policies("team-ai")
        self.assertEqual(len(found), 1)
        spec = found[0]["spec"]
        self.assertEqual(spec["podSelector"]["matchLabels"], {"app": "team-ai"})
        self.assertIn("Ingress", spec["policyTypes"])
        peers = [p for rule in spec["ingress"] for p in rule["from"]]
        for peer in peers:
            self.assertEqual(list(peer), ["podSelector"])
        self.assertEqual({p["podSelector"]["matchLabels"]["app"] for p in peers},
                         {"team-gateway", "team-search-indexer", "team-domain", "prometheus"})


if __name__ == "__main__":
    unittest.main()
