"""Code, compose and the cluster values agree on the settings and topics of every chart service.

A key reaches a cluster pod from services/<svc>.yaml, from global.env of the environment file, from the Secret
of the service (secrets.keys) or from an ENV of its image. local-only-keys.yaml lists the compose keys that stay out.
Run: python -m pytest infra/gitops/tests/test_config_agreement.py -q   (from the repo root)
"""
import json
import re
import shutil
import sys
import tempfile
import unittest
from pathlib import Path

from test_deploy_go_sdk_v1_manifests import (
    APPSETS,
    GO_SERVICES,
    ROOT,
    SERVICES,
    UNITS,
    WORKSPACE,
    baseline,
    shared_values,
    unit_dir,
    yq_docs,
    yq_json,
)

sys.path.insert(0, str(WORKSPACE / "tools/devenv"))
import required_settings  # noqa: E402
from required_settings import KEPT_DEFAULTS  # noqa: E402

COMPOSE_FILES = ("infra/compose/services.yaml", "compose.yaml")
TOPICS = WORKSPACE / "infra/compose/topics.txt"
SHARED_IMAGE = WORKSPACE / "infra/docker/go.Dockerfile"
SECRET_KEYS = {"DATABASE_URL", "ERASURE_TOMBSTONE_SECRET", "LOG_KEY_FP_SECRET", "JWT_PRIVATE_KEY", "JWT_KID", "REFRESH_TOKEN_HMAC_SECRET",
               "STORAGE_ACCESS_KEY", "STORAGE_SECRET_KEY", "AUTH_API_KEYS", "GA4_USER_ID_HMAC_KEY"}


def go_settings(svc):
    found = {}
    for program in required_settings.programs(baseline(svc)):
        found |= required_settings.go_settings(WORKSPACE, UNITS[svc]["path"], program)
    return found


def required_keys(svc, strict=True):
    path = UNITS[svc]["path"]
    return set().union(*(required_settings.required_keys(WORKSPACE, path, strict, program) for program in required_settings.programs(baseline(svc))))


def code_defaults(svc):
    if svc in GO_SERVICES:
        return {k: d for k, (d, _, _) in go_settings(svc).items() if d}
    found = {}
    for path in (unit_dir(svc) / "app/core/config").glob("*.py"):
        for key, value in re.findall(r"(?m)^    ([A-Z][A-Z0-9_]+): [^=\n]+= (?:Field\(default=)?(\"[^\"]*\"|[\w.]+)",
                                     path.read_text()):
            found[key] = {"True": "true", "False": "false"}.get(value, value.strip('"'))
    for path in (unit_dir(svc) / "src/lib/flags").glob("config.ts"):
        found.update(re.findall(r'env\.([A-Z0-9_]+)\?\.trim\(\) \|\| "([^"]*)"', path.read_text()))
    return found


def raw_compose_env(svc):
    for name in COMPOSE_FILES:
        for doc in yq_docs((WORKSPACE / name).read_text()):
            unit = (doc.get("services") or {}).get(svc)
            if unit:
                env = unit.get("environment") or {}
                if isinstance(env, list):
                    env = dict(item.partition("=")[::2] for item in env)
                return {k: "" if v is None else str(v).lower() if isinstance(v, bool) else str(v) for k, v in env.items()}
    raise AssertionError(f"{svc} is in no compose file")


def compose_env(svc):
    return {k: re.sub(r"^\$\{\w+:-(.*)\}$", r"\1", v) for k, v in raw_compose_env(svc).items()}


def secret_keys(svc):
    secrets = baseline(svc).get("secrets") or {}
    return set(secrets.get("keys") or []) if secrets.get("enabled") else set()


def image_env(svc):
    own = unit_dir(svc) / "Dockerfile"
    text = (own if own.is_file() else SHARED_IMAGE).read_text().replace("\\\n", " ")
    return {k for line in re.findall(r"(?m)^ENV (.*)$", text) for k in re.findall(r"([A-Z][A-Z0-9_]*)=", line)}


def global_env():
    return set.intersection(*(set(shared_values(env)["global"]["env"]) for env in APPSETS))


def local_only():
    by_reason = yq_json((ROOT / "tests/local-only-keys.yaml").read_text())
    return {svc: {key for keys in reasons.values() for key in keys} for svc, reasons in by_reason.items()}


def cluster_keys(svc):
    return set(baseline(svc).get("env") or {}) | global_env() | secret_keys(svc) | image_env(svc)


class Settings(unittest.TestCase):
    def test_the_scan_finds_the_known_required_keys(self):
        self.assertLessEqual({"UPSTREAM_EVAL_ADDR", "JWKS_URL", "GRPC_PORT", "ENV"}, required_keys("gateway"))
        self.assertLessEqual({"SELLER_TERMS_VERSIONS", "LEGAL_TERMS_VERSIONS", "PRIVACY_POLICY_VERSIONS",
                              "REFRESH_TOKEN_HMAC_SECRET", "UPSTREAM_PAYMENT_ADDR"}, required_keys("identity"))
        self.assertLessEqual({"STORAGE_ENDPOINT", "STORAGE_ACCESS_KEY", "DATABASE_URL"},
                             required_keys("verification"))
        self.assertIn("UPSTREAM_VERIFICATION_ADDR", required_keys("payment"))
        self.assertIn("STORAGE_SECRET_KEY", secret_keys("verification"))
        self.assertNotIn("STORAGE_SECRET_KEY", secret_keys("payment"))

    def test_the_scan_knows_what_only_the_strict_mode_refuses(self):
        for svc, keys in (("listing", {"STORAGE_ACCESS_KEY", "STORAGE_SECRET_KEY"}), ("notification", {"BUYER_APP_URL"}),
                          ("analytics", {"GA4_API_SECRET", "GA4_MEASUREMENT_ID", "GA4_EXPORT_DATASET"}), ("payment", {"LOG_KEY_FP_SECRET"})):
            with self.subTest(svc=svc):
                self.assertLessEqual(keys, required_keys(svc))
                self.assertFalse(keys & required_keys(svc, strict=False))
        self.assertNotIn("MOCK_DATA", required_keys("payment"))

    def test_the_settings_of_a_worker_are_checked_with_its_own_env(self):
        with tempfile.TemporaryDirectory() as tmp:
            root, path = Path(tmp), UNITS["search"]["path"]
            for part in ("infra/gitops/services", "infra/gitops/envs", "packages/go/pkg/config", f"{path}/internal/config"):
                shutil.copytree(WORKSPACE / part, root / part)
            file = root / "infra/gitops/envs/staging/services/search.yaml"
            worker = {"name": "search-indexer", "command": ["/indexer"]}
            for more, want in (({}, ["UPSTREAM_AI_ADDR"]), ({"env": {"UPSTREAM_AI_ADDR": "ai:50060"}}, [])):
                file.write_text(json.dumps({"secrets": {"enabled": True}, "env": {"UPSTREAM_AI_ADDR": None}, "workers": [{**worker, **more}]}))
                self.assertEqual(required_settings.missing(root, path, "staging", "search"), want)
            file.write_text(json.dumps({"env": {"UPSTREAM_AI_ADDR": None}, "workers": []}))
            self.assertEqual(required_settings.missing(root, path, "staging", "search"), ["DATABASE_URL"])

    def test_every_required_and_compose_key_reaches_the_cluster_or_is_local_only(self):
        excused = local_only()
        for svc in SERVICES:
            with self.subTest(svc=svc):
                required = required_keys(svc) if svc in GO_SERVICES else set()
                defaults, compose = code_defaults(svc), compose_env(svc)
                wanted = {k for k, v in compose.items() if defaults.get(k) != v and not k.startswith("NEXT_PUBLIC_")}
                missing = (required | wanted) - cluster_keys(svc) - excused["all"] - excused.get(svc, set())
                self.assertEqual(sorted(missing), [])

    def test_a_local_only_key_is_in_no_manifest(self):
        excused = local_only()
        self.assertLessEqual(set(excused) - {"all"}, set(SERVICES))
        for svc in SERVICES:
            with self.subTest(svc=svc):
                self.assertEqual(sorted(cluster_keys(svc) & (excused["all"] | excused.get(svc, set()))), [])

    def test_no_value_repeats_a_code_default(self):
        for svc in SERVICES:
            with self.subTest(svc=svc):
                defaults = code_defaults(svc)
                repeated = [k for k, v in (baseline(svc).get("env") or {}).items()
                            if defaults.get(k) == str(v) and not KEPT_DEFAULTS.match(k)]
                self.assertEqual(repeated, [])

    def test_no_compose_value_of_a_go_service_repeats_a_code_default(self):
        for svc in GO_SERVICES:
            with self.subTest(svc=svc):
                defaults = code_defaults(svc)
                repeated = [k for k, v in raw_compose_env(svc).items()
                            if defaults.get(k) == v and not k.startswith("UPSTREAM_") and not KEPT_DEFAULTS.match(k)]
                self.assertEqual(repeated, [])

    def test_secrets_are_named_not_set_in_values(self):
        for svc in SERVICES:
            with self.subTest(svc=svc):
                self.assertLessEqual(secret_keys(svc), SECRET_KEYS)
                if svc in GO_SERVICES:
                    migrates = {"DATABASE_URL"} if (baseline(svc).get("migrate") or {}).get("enabled") else set()
                    self.assertLessEqual(secret_keys(svc), set(go_settings(svc)) | migrates)
                self.assertEqual(sorted(SECRET_KEYS & set(baseline(svc).get("env") or {})), [])

    def test_no_settings_file_holds_a_value_of_a_secret_key(self):
        def set_keys(values):
            return set(values.get("env") or {}) | set((values.get("global") or {}).get("env") or {}) | set(values.get("build") or {})

        files = [*(ROOT / "services").glob("*.yaml"), *(ROOT / "envs").rglob("*.yaml")]
        self.assertGreater(len(files), len(SERVICES) + 5)
        values = {path: yq_json(path.read_text()) for path in files}
        named = {key for v in values.values() for part in ("keys", "extraKeys") for key in (v.get("secrets") or {}).get(part) or []}
        self.assertLessEqual({"SEED_ADMIN_PASSWORD", "JWT_PRIVATE_KEY"}, named)
        for path, found in values.items():
            with self.subTest(file=str(path.relative_to(ROOT))):
                self.assertEqual(sorted((SECRET_KEYS | named) & set_keys(found)), [])


def topics_created(text):
    text = text.replace("\\\n", " ")
    found = set()
    for names, body in re.findall(r"for \w+ in ([^;]*);\s*do(.*?)\bdone", text, re.S):
        if "topic create" in body:
            found |= set(names.split())
    for line in re.findall(r"topic create ([^|\n]*)", text):
        found |= {w for w in line.split(" -")[0].split() if re.fullmatch(r"[a-z0-9-]+(\.[a-z0-9-]+)+", w)}
    return found


class Topics(unittest.TestCase):
    def test_compose_and_the_cluster_create_the_same_topics(self):
        compose = set(TOPICS.read_text().split())
        self.assertIn("order.events", compose)
        self.assertEqual(compose, topics_created((ROOT / "platform/infra/redpanda.yaml").read_text()))


if __name__ == "__main__":
    unittest.main()
