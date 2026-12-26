import base64
import json
import os
import re
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from test_deploy_go_sdk_v1_manifests import (
    DATABASES,
    ROOT,
    WORKSPACE,
    env_of,
    literal_values,
    of_kind,
    yaml_files,
    yq_docs,
)

CLUSTER = WORKSPACE / "infra/cluster"
COMPOSE_BOOTSTRAP = WORKSPACE / "infra/compose/postgres-init/10-create-service-databases.sh"
POSTGRES = ROOT / "platform/postgres/postgres.yaml"
LOOP = "for unit in $SERVICES; do\n"
ROLES = {f"{unit}_{role}" for unit in DATABASES for role in ("migrator", "app")}
DATABASE_KEYS = {"postgres", "eval_ro"} | ROLES
KMS_KEY = r"\A[a-z-]+:[A-Za-z0-9+/]{43}=\Z"
KUBECTL = f"""#!{sys.executable}
import json, os, sys
from pathlib import Path
import yaml

store, args = Path(os.environ["STORE"]), sys.argv[1:]
with open(os.environ["CALLS"], "a") as calls:
    calls.write(json.dumps(args) + "\\n")
assert args[:2] == ["--context", "kind-marketplace"], args
args = args[2:]
if args[:2] == ["get", "namespace"]:
    assert args[3:] == ["--ignore-not-found", "-o", "name"], args
    if (store / args[2]).is_dir():
        print("namespace/" + args[2])
    sys.exit()
if args[:2] == ["create", "namespace"]:
    (store / args[2]).mkdir()
    sys.exit()
assert args[0] == "-n", args
space, args = store / args[1], args[2:]
if not space.is_dir():
    sys.exit("namespace not found")
if args[:2] == ["get", "secret"]:
    file = space / args[2]
    assert args[3:5] == ["--ignore-not-found", "-o"], args
    if file.exists():
        data = json.loads(file.read_text())
        print("secret/" + args[2] if args[5] == "name" else "\\n".join(f"{{k}} {{v}}" for k, v in data.items()))
elif args == ["create", "-f", "-"]:
    doc = yaml.safe_load(sys.stdin)
    assert (doc["apiVersion"], doc["kind"]) == ("v1", "Secret"), doc
    with open(space / doc["metadata"]["name"], "x") as file:
        json.dump(doc["data"], file)
    print("secret/" + doc["metadata"]["name"] + " created")
elif args[:2] == ["patch", "secret"] and args[3:] == ["--type", "merge", "--patch-file", "/dev/stdin"]:
    file, patch = space / args[2], yaml.safe_load(sys.stdin)
    assert list(patch) == ["data"], patch
    file.write_text(json.dumps({{**json.loads(file.read_text()), **patch["data"]}}))
else:
    sys.exit(f"unknown call {{args}}")
"""


class FakeCluster:
    def __init__(self, folder, scripts=CLUSTER):
        self.folder, self.scripts = Path(folder), scripts
        self.store = self.folder / "store"
        self.store.mkdir()
        self.calls = self.folder / "calls"
        self.calls.touch()
        kubectl = self.folder / "kubectl"
        kubectl.write_text(KUBECTL)
        kubectl.chmod(0o755)
        self.output = ""

    def run(self, script, *args):
        env = {**os.environ, "PATH": f"{self.folder}:{os.environ['PATH']}", "STORE": str(self.store), "CALLS": str(self.calls)}
        res = subprocess.run(["bash", str(self.scripts / script), *args], env=env, capture_output=True, text=True)
        self.output += res.stdout + res.stderr
        return res

    def secrets(self, namespace):
        return {f"{file.name}/{key}": base64.b64decode(value, validate=True).decode()
                for file in (self.store / namespace).iterdir() for key, value in json.loads(file.read_text()).items()}

    def shown(self):
        return self.output + self.calls.read_text()


def head_and_body(script):
    head, found, body = script.partition(LOOP)
    assert found, "the script has no loop over the units"
    return head, found + body


class DatabaseSecrets(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.cluster = FakeCluster(tmp.name)

    def run_script(self, *args):
        res = self.cluster.run("db-secrets.sh", *args)
        self.assertEqual(res.returncode, 0, res.stderr)
        return self.cluster.secrets(args[0])

    def test_a_namespace_gets_its_own_database_passwords(self):
        found = self.run_script("e2e-one", "audit", "gateway", "buyer", "referral")
        passwords = {k.removeprefix("postgres-passwords/"): v for k, v in found.items() if k.startswith("postgres-passwords/")}
        self.assertEqual(set(passwords), DATABASE_KEYS)
        self.assertEqual(len(set(passwords.values())), len(DATABASE_KEYS))
        for value in passwords.values():
            self.assertRegex(value, r"\A[0-9a-f]{48}\Z")
        urls = {k: v for k, v in found.items() if not k.startswith(("postgres-passwords/", "minio-credentials/"))}
        self.assertEqual(urls, {
            f"{unit}-{secret}/DATABASE_URL":
                f"postgres://{unit}_{role}:{passwords[f'{unit}_{role}']}@postgres:5432/{unit}_db?sslmode=disable"
            for unit in ("audit", "referral") for secret, role in (("env", "app"), ("migrate", "migrator"))})
        other = self.run_script("e2e-two", "audit")
        self.assertFalse(set(passwords.values()) & {v for k, v in other.items() if k.startswith("postgres-passwords/")})
        for value in {*found.values(), *other.values()} - {"minioadmin"}:
            self.assertNotIn(value, self.cluster.shown())
            self.assertNotIn(base64.b64encode(value.encode()).decode(), self.cluster.shown())

    def test_only_missing_secrets_and_keys_are_added(self):
        first = self.run_script("agora-dev", "audit")
        file = self.cluster.store / "agora-dev/postgres-passwords"
        file.write_text(json.dumps({k: v for k, v in json.loads(file.read_text()).items() if k != "referral_app"}))
        second = self.run_script("agora-dev", "audit", "referral")
        self.assertRegex(second["postgres-passwords/referral_app"], r"\A[0-9a-f]{48}\Z")
        kept = {k: v for k, v in first.items() if k != "postgres-passwords/referral_app"}
        self.assertEqual({k: second[k] for k in kept}, kept)
        self.assertEqual(self.run_script("agora-dev", "audit", "referral"), second)

    def test_the_minio_of_a_preview_has_the_credentials_of_compose(self):
        first = self.run_script("e2e-one", "audit")
        minio = {k.removeprefix("minio-credentials/"): v for k, v in first.items() if k.startswith("minio-credentials/")}
        self.assertRegex(minio.pop("MINIO_KMS_SECRET_KEY"), KMS_KEY)
        self.assertEqual(minio, {"MINIO_ROOT_USER": "minioadmin", "MINIO_ROOT_PASSWORD": "minioadmin"})
        self.assertEqual(self.run_script("e2e-one", "audit"), first)
        self.assertFalse([k for k in self.run_script("agora-dev", "audit") if k.startswith("minio-credentials/")])

    def test_a_wrong_call_changes_nothing(self):
        for args in ((), ("e2e-x", "adit"), ("e2e-x", "audit", "adit")):
            with self.subTest(args=args):
                self.assertNotEqual(self.cluster.run("db-secrets.sh", *args).returncode, 0)
        self.assertEqual(list(self.cluster.store.iterdir()), [])


class DatabaseBootstrap(unittest.TestCase):
    def setUp(self):
        self.docs = yq_docs(POSTGRES.read_text())
        self.config = of_kind(self.docs, "ConfigMap")[0]["data"]
        self.server = of_kind(self.docs, "Deployment")[0]["spec"]["template"]["spec"]
        self.job = of_kind(self.docs, "Job")[0]["spec"]["template"]["spec"]

    def test_compose_and_the_cluster_share_one_bootstrap(self):
        head, body = head_and_body(COMPOSE_BOOTSTRAP.read_text())
        self.assertEqual(head_and_body(self.config["init.sh"])[1], body)
        self.assertEqual(self.config["SERVICES"], re.search(r'(?m)^SERVICES="(.*)"$', head).group(1))
        self.assertEqual(sorted(self.config["SERVICES"].split()), DATABASES)

    def test_the_server_and_the_job_run_the_script_with_the_mounted_passwords(self):
        self.assertIn('cat "/passwords/$1"', head_and_body(self.config["init.sh"])[0])
        for pod in (self.server, self.job):
            volumes = {v["name"]: v for v in pod["volumes"]}
            mounts = {m["mountPath"]: volumes[m["name"]] for m in pod["containers"][0]["volumeMounts"]}
            self.assertEqual(mounts["/passwords"]["secret"], {"secretName": "postgres-passwords"})
            self.assertEqual(mounts["/docker-entrypoint-initdb.d"]["configMap"]["name"], "postgres-init")
        server, job = env_of(self.server["containers"][0]), {e["name"]: e for e in self.job["containers"][0]["env"]}
        self.assertEqual(server["POSTGRES_PASSWORD_FILE"], "/passwords/postgres")
        self.assertEqual(job["PGPASSWORD"]["valueFrom"], {"secretKeyRef": {"name": "postgres-passwords", "key": "postgres"}})
        self.assertIn("/docker-entrypoint-initdb.d/init.sh", self.job["containers"][0]["args"][0])

    def test_no_password_is_an_argument_of_a_command(self):
        for script in (COMPOSE_BOOTSTRAP.read_text(), self.config["init.sh"]):
            commands = script.replace("\\\n", " ").splitlines()
            calls = [line for line in commands if re.search(r"\bpsql\b", line)]
            self.assertEqual(len(calls), 2)
            for call in calls:
                self.assertNotIn("password", call[call.index("psql"):].lower())
            self.assertEqual(re.findall(r"(?m)^ *\\getenv (\w+) (\w+)$", script), [
                ("migrator_password", "MIGRATOR_PASSWORD"), ("app_password", "APP_PASSWORD"), ("ro_password", "RO_PASSWORD")])

    def test_the_job_that_sets_the_passwords_does_not_run_as_root(self):
        self.assertEqual(self.job["securityContext"], {"runAsNonRoot": True, "runAsUser": 70, "runAsGroup": 70})
        self.assertEqual(self.job["containers"][0]["securityContext"], {"allowPrivilegeEscalation": False})
        for pod in (self.server, self.job):
            self.assertIs(pod["automountServiceAccountToken"], False)

    def test_no_manifest_holds_a_database_password(self):
        address = re.compile(r"postgres(?:ql)?://[^\s\"'@/]*:(?!\$\{)[^\s\"'@/]+@")
        self.assertRegex("postgres://audit_app:abc@postgres:5432/audit_db", address)
        files = [p for p in [*yaml_files(ROOT), *yaml_files(CLUSTER)] if ROOT / "tests" not in p.parents and ROOT / "chart" not in p.parents]
        self.assertIn(POSTGRES, files)
        for path in files:
            with self.subTest(file=str(path.relative_to(WORKSPACE))):
                text = path.read_text()
                self.assertNotRegex(text, address)
                self.assertNotRegex(text, r"[a-z]_pass\b")
                for doc in yq_docs(text):
                    self.assertEqual(literal_values(doc, {"PGPASSWORD", "POSTGRES_PASSWORD", "DATABASE_URL"}), [])


if __name__ == "__main__":
    unittest.main()
