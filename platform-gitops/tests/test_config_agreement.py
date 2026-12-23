"""Code, compose and the cluster values agree on the settings and topics of every chart service.

A key reaches a cluster pod from services/<svc>.yaml, from global.env of envs/local.yaml, from the Vault bag
of the service or from an ENV of its image. local-only-keys.yaml lists the compose keys that stay out.
Run: python -m pytest platform-gitops/tests/test_config_agreement.py -q   (from the repo root)
"""
import re
import unittest

from test_deploy_go_sdk_v1_manifests import GO_SERVICES, ROOT, SERVICES, WORKSPACE, baseline, unit_dir, yq_docs, yq_json

COMPOSE_FILES = ("docker-compose.services.yaml", "docker-compose.yaml")
TOPICS = WORKSPACE / "platform-core/infra/topics.txt"
SHARED_IMAGE = WORKSPACE / "infra/docker/go.Dockerfile"
SDK_CONFIG = WORKSPACE / "packages/go/pkg/config/groups.go"
STRUCT = re.compile(r"(?ms)^type (\w+) struct \{\n(.*?)^\}")
FIELD = re.compile(r'`env:"([A-Z0-9_]+)([^"]*)"(?:\s+default:"([^"]*)")?')
KEPT_DEFAULTS = re.compile(r"^(UPSTREAM_\w+_ADDR|PROMETHEUS_URL|JAEGER_\w+_URL)$")
SECRET_KEYS = {"DATABASE_URL", "LOG_KEY_FP_SECRET", "JWT_PRIVATE_KEY", "JWT_KID", "REFRESH_TOKEN_HMAC_SECRET",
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


def vault_keys(svc):
    values = baseline(svc)
    if not (values.get("secrets") or {}).get("enabled"):
        return set()
    docs = yq_docs((ROOT / "platform/vault-config/vault-config.yaml").read_text())
    data = next(d["data"] for d in docs if "SERVICES" in (d.get("data") or {}))
    if svc not in data["SERVICES"].split():
        return set()
    script = data["config.sh"]
    own = re.search(rf'vault kv put "svc/{svc}/config"(.*?)>/dev/null', script, re.S)
    bag = own[1] if own else re.search(r'vault kv put "svc/\$\{svc\}/config"(.*?)>/dev/null', script, re.S)[1]
    keys = set()
    for variable, key in re.findall(r"\$\{(\w+):\+([A-Z0-9_]+)=", bag):
        owner = re.search(rf'if \[ "\$svc" = "([\w-]+)" \]; then\n\s*{variable}=', script)
        if owner and owner[1] == svc:
            keys.add(key)
    keys |= set(re.findall(r"(?:^|\s)([A-Z][A-Z0-9_]+)=", re.sub(r"\$\{\w+:\+[^}]*\}", "", bag)))
    if values["secrets"].get("jwtShared"):
        keys |= {"JWT_PRIVATE_KEY", "JWT_KID"}
    return keys


def image_env(svc):
    own = unit_dir(svc) / "Dockerfile"
    text = (own if own.is_file() else SHARED_IMAGE).read_text().replace("\\\n", " ")
    return {k for line in re.findall(r"(?m)^ENV (.*)$", text) for k in re.findall(r"([A-Z][A-Z0-9_]*)=", line)}


def global_env():
    return yq_json((ROOT / "envs/local.yaml").read_text())["global"]["env"]


def local_only():
    by_reason = yq_json((ROOT / "tests/local-only-keys.yaml").read_text())
    return {svc: {key for keys in reasons.values() for key in keys} for svc, reasons in by_reason.items()}


def cluster_keys(svc):
    return set(baseline(svc).get("env") or {}) | set(global_env()) | vault_keys(svc) | image_env(svc)


class Settings(unittest.TestCase):
    def test_the_scan_finds_the_known_required_keys(self):
        self.assertLessEqual({"UPSTREAM_EVAL_ADDR", "JWKS_URL", "GRPC_PORT", "ENV"}, required_keys("team-gateway"))
        self.assertLessEqual({"SELLER_TERMS_VERSIONS", "LEGAL_TERMS_VERSIONS", "PRIVACY_POLICY_VERSIONS",
                              "REFRESH_TOKEN_HMAC_SECRET", "UPSTREAM_PAYMENT_ADDR"}, required_keys("team-identity"))
        self.assertLessEqual({"STORAGE_ENDPOINT", "STORAGE_ACCESS_KEY", "DATABASE_URL"},
                             required_keys("team-verification"))
        self.assertIn("UPSTREAM_VERIFICATION_ADDR", required_keys("team-payment"))
        self.assertIn("STORAGE_SECRET_KEY", vault_keys("team-verification"))
        self.assertNotIn("STORAGE_SECRET_KEY", vault_keys("team-payment"))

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
        for svc in sorted(set(GO_SERVICES) - {"order"}):
            with self.subTest(svc=svc):
                defaults = code_defaults(svc)
                repeated = [k for k, v in raw_compose_env(svc).items()
                            if defaults.get(k) == v and not k.startswith("UPSTREAM_") and not KEPT_DEFAULTS.match(k)]
                self.assertEqual(repeated, [])

    def test_secrets_come_from_vault_not_from_values(self):
        for svc in SERVICES:
            with self.subTest(svc=svc):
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
