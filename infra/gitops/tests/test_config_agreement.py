"""Code, compose and the cluster values agree on the settings and topics of every chart service.

A key reaches a cluster pod from services/<svc>.yaml, from global.env of the environment file, from the Secret
of the service (secrets.keys) or from an ENV of its image. local-only-keys.yaml lists the compose keys that stay out.
Run: python -m pytest infra/gitops/tests/test_config_agreement.py -q   (from the repo root)
"""
import re
import unittest

from test_deploy_go_sdk_v1_manifests import (
    APPSETS,
    GO_SERVICES,
    ROOT,
    SERVICES,
    WORKSPACE,
    baseline,
    shared_values,
    unit_dir,
    yq_docs,
    yq_json,
)

COMPOSE_FILES = ("infra/compose/services.yaml", "compose.yaml")
TOPICS = WORKSPACE / "infra/compose/topics.txt"
SHARED_IMAGE = WORKSPACE / "infra/docker/go.Dockerfile"
SDK_CONFIG = WORKSPACE / "packages/go/pkg/config/groups.go"
STRUCT = re.compile(r"(?ms)^type (\w+) struct \{\n(.*?)^\}")
FIELD = re.compile(r'`env:"([A-Z0-9_]+)([^"]*)"(?:\s+default:"([^"]*)")?')
KEPT_DEFAULTS = re.compile(r"^(UPSTREAM_\w+_ADDR|PROMETHEUS_URL|JAEGER_\w+_URL)$")
SECRET_KEYS = {"DATABASE_URL", "ERASURE_TOMBSTONE_SECRET", "LOG_KEY_FP_SECRET", "JWT_PRIVATE_KEY", "JWT_KID", "REFRESH_TOKEN_HMAC_SECRET",
               "STORAGE_ACCESS_KEY", "STORAGE_SECRET_KEY", "AUTH_API_KEYS"}


def go_settings(svc):
    code = (unit_dir(svc) / "internal/config/config.go").read_text()
    sdk = SDK_CONFIG.read_text()
    structs = {name: (body, code) for name, body in STRUCT.findall(code)}
    structs.update({f"sdkconfig.{name}": (body, sdk) for name, body in STRUCT.findall(sdk)})
    fields, seen, todo = {}, set(), ["Settings"]
    while todo:
        name = todo.pop()
        if name in seen or name not in structs:
            continue
        seen.add(name)
        body, source = structs[name]
        for line in body.splitlines():
            field = FIELD.search(line)
            if field:
                key, options, default = field.groups()
                fields[key] = (default or "", options, source)
            else:
                todo += re.findall(r"^\s*(?:\w+\s+)?((?:sdkconfig\.)?[A-Z]\w*)\s*$", line.split("//")[0])
    return fields


def required_keys(svc):
    found = set()
    for key, (default, options, source) in go_settings(svc).items():
        named = re.search(rf'(?<!Getenv\()"{key}"[,)}}:]|{key} is required', source)
        if "required" in options or KEPT_DEFAULTS.match(key) and key.startswith("UPSTREAM_") or named and not default:
            found.add(key)
    return found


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
