import base64
import json
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from test_deploy_go_sdk_v1_manifests import DB_SERVICES, ROOT, UNITS, WORKSPACE, baseline, env_of, migration_image, of_kind, yq_docs, yq_json
from test_deploy_go_sdk_v1_manifests import SERVICES as CHART_SERVICES
from test_dev_environment import CLUSTER, DATABASE_KEYS, KMS_KEY, FakeCluster

sys.path.insert(0, str(WORKSPACE / "tools/devenv"))
import required_settings  # noqa: E402

ENVS = ROOT / "envs"
ENVIRONMENTS = sorted(p.name for p in ENVS.iterdir() if p.is_dir() and p.name != "e2e")
APPSETS = ROOT / "environments/appsets.yaml"
ROOT_APP = CLUSTER / "argocd/environments-root-app.yaml"
SEED = {"SEED_ADMIN_ENABLED", "SEED_ADMIN_PASSWORD"}
MINIO_KEYS = {"MINIO_ROOT_USER", "MINIO_ROOT_PASSWORD", "MINIO_KMS_SECRET_KEY"}
STORAGE = {"STORAGE_ACCESS_KEY": "MINIO_ROOT_USER", "STORAGE_SECRET_KEY": "MINIO_ROOT_PASSWORD"}
FORCE_HTTPS = "nginx.ingress.kubernetes.io/force-ssl-redirect"
BUYER_HOST = "marketplace.localtest.me"
NAMES_THE_BUYER_HOST = {"buyer": f'"host": "{BUYER_HOST}"', "notification": f'"value": "http://{BUYER_HOST}"'}
RELEASE = {"configRevision": "abc", "context": "some", "tag": "sha-1", "migrateTag": "sha-2"}


def services_of(env):
    return sorted(p.stem for p in (ENVS / env / "services").glob("*.yaml"))


def settings(env, service):
    return yq_json((ENVS / env / "services" / f"{service}.yaml").read_text())


def stores_of(env):
    return yq_json((ENVS / env / "stores.yaml").read_text())["stores"]


def appsets():
    return {d["metadata"]["name"]: d["spec"] for d in yq_docs(APPSETS.read_text())}


def git_generators(node):
    if isinstance(node, dict):
        if "git" in node:
            yield node["git"]
        for value in node.values():
            yield from git_generators(value)
    elif isinstance(node, list):
        for value in node:
            yield from git_generators(value)


def fill(node, params):
    if isinstance(node, dict):
        return {fill(k, params): fill(v, params) for k, v in node.items()}
    if isinstance(node, list):
        return [fill(v, params) for v in node]
    return re.sub(r"\{\{ ?\.([\w.]+) ?\}\}", lambda m: params[m[1]], node) if isinstance(node, str) else node


def application(kind, env, running=True, **params):
    params = {"path.basename": env, "running": str(running).lower(), **RELEASE, **params}
    return fill(appsets()[f"environment-{kind}"]["template"], params)


def render(app, sets=()):
    spec = app["spec"]
    source = next(s for s in spec.get("sources") or [spec["source"]] if "helm" in s)
    helm = source["helm"]
    cmd = ["helm", "template", helm.get("releaseName", "stores"), str(ROOT / source["path"]), "--namespace", spec["destination"]["namespace"]]
    for name in helm.get("valueFiles", []):
        file = ROOT / name.removeprefix("$values/")
        if file.exists() or "/services/" not in name.removeprefix("$values/"):
            cmd += ["-f", str(file)]
    for p in helm["parameters"]:
        cmd += ["--set-string" if p.get("forceString") else "--set", f"{p['name']}={p['value']}"]
    for item in sets:
        cmd += ["--set", item]
    res = subprocess.run(cmd, capture_output=True, text=True)
    assert res.returncode == 0, res.stderr
    return yq_docs(res.stdout)


def service(env, name, sets=(), **params):
    return render(application("services", env, name=name, **params), sets)


def stores(env, **params):
    return render(application("platform", env, stores=stores_of(env), **params))


class Template(unittest.TestCase):
    def test_every_environment_folder_is_complete(self):
        self.assertIn("dev", ENVIRONMENTS)
        for env in ENVIRONMENTS:
            with self.subTest(env=env):
                self.assertEqual({p.name for p in (ENVS / env).iterdir()}, {"services", "state.yaml", "stores.yaml", "values.yaml"})
                state = yq_json((ENVS / env / "state.yaml").read_text())
                self.assertEqual(list(state), ["running"])
                self.assertIsInstance(state["running"], bool)
                listed = stores_of(env).strip("{}").split(",")
                self.assertIn("postgres/postgres.yaml", listed)
                for path in listed:
                    self.assertTrue((ROOT / "platform" / path).is_file(), path)
                self.assertTrue(services_of(env))
                self.assertLessEqual(set(services_of(env)), set(CHART_SERVICES))

    def test_the_template_names_no_environment(self):
        for path in (APPSETS, ROOT_APP, CLUSTER / "Makefile", CLUSTER / "env-secrets.sh", CLUSTER / "ingress-cert.sh"):
            for env in ENVIRONMENTS:
                self.assertNotRegex(path.read_text(), rf"(?<![\w/]){env}(?!\w|/null|env/|/stdin)", path.name)
        for kind, name in (("platform", "platform"), ("services", "audit")):
            app = application(kind, "other", name="audit", stores="{a.yaml}")
            self.assertEqual((app["metadata"]["name"], app["spec"]["destination"]["namespace"]), (f"other-{name}", "agora-other"))
        self.assertEqual(yq_json(ROOT_APP.read_text())["spec"]["source"]["path"], "environments")

    def test_release_files_are_read_at_the_head_and_settings_at_their_revision(self):
        paths = {"environment-platform": [{"path": "envs/{{.path.basename}}/releases/platform.yaml"}],
                 "environment-services": [{"path": "envs/{{.path.basename}}/releases/*.yaml"},
                                          {"path": "envs/{{.path.basename}}/releases/platform.yaml", "exclude": True}]}
        self.assertEqual(set(appsets()), set(paths))
        for name, spec in appsets().items():
            with self.subTest(appset=name):
                state, release = git_generators(spec["generators"])
                self.assertEqual((release["revision"], release["files"]), ("main", paths[name]))
                self.assertEqual((state.get("pathParamPrefix"), release["pathParamPrefix"]), (None, "release"))
                template = spec["template"]["spec"]
                for source in template.get("sources") or [template["source"]]:
                    self.assertEqual(source["targetRevision"], "{{.configRevision}}")

    def test_the_state_is_read_at_the_head_and_passed_as_a_boolean(self):
        for name, spec in appsets().items():
            with self.subTest(appset=name):
                state = next(git_generators(spec["generators"]))
                self.assertEqual((state["revision"], state["files"]), ("main", [{"path": "envs/*/state.yaml"}]))
                template = spec["template"]["spec"]
                helm = next(s["helm"] for s in template.get("sources") or [template["source"]] if "helm" in s)
                self.assertIn({"name": "running", "value": "{{.running}}"}, helm["parameters"])
        for env in ENVIRONMENTS:
            docs = [*service(env, "audit", running=False), *stores(env, running=False)]
            self.assertEqual({d["spec"]["replicas"] for d in of_kind(docs, "Deployment")}, {0})
            self.assertEqual(of_kind(docs, "Job"), [])

    def test_a_matrix_is_nested_only_once(self):
        def depth(node):
            children = node.values() if isinstance(node, dict) else node if isinstance(node, list) else []
            return max(map(depth, children), default=0) + (isinstance(node, dict) and "matrix" in node)

        for name, spec in appsets().items():
            self.assertLessEqual(depth(spec["generators"]), 2, name)

    def test_removing_a_release_file_keeps_the_stores(self):
        self.assertTrue(appsets()["environment-platform"]["syncPolicy"]["preserveResourcesOnDeletion"])


class Isolation(unittest.TestCase):
    def test_no_rendered_object_names_another_environment(self):
        for env in ENVIRONMENTS:
            foreign = {f"agora-{other}" for other in {*ENVIRONMENTS, "dev", "staging"} - {env}}
            for name in [*CHART_SERVICES, None]:
                with self.subTest(env=env, service=name or "stores"):
                    runs = name in services_of(env)
                    docs = service(env, name, ["autoscaling.enabled=true"] + ([] if runs else ["secrets.enabled=true"])) if name else stores(env)
                    self.assertTrue(docs)
                    self.assertEqual({d["metadata"].get("namespace", f"agora-{env}") for d in docs}, {f"agora-{env}"})
                    text = json.dumps(docs)
                    if name in NAMES_THE_BUYER_HOST and not runs:
                        self.assertEqual(text.count(NAMES_THE_BUYER_HOST[name]), 1)
                        text = text.replace(NAMES_THE_BUYER_HOST[name], "")
                    self.assertNotIn("marketplace", text)
                    self.assertLessEqual(set(re.findall(r"[\w-]+\.([\w-]+)\.svc\b", text)), {f"agora-{env}"})
                    self.assertFalse({name for name in foreign if name in text})

    def test_public_hosts_belong_to_the_environment_and_use_https(self):
        for env in ENVIRONMENTS:
            hosts = []
            for name in services_of(env):
                with self.subTest(env=env, service=name):
                    docs = service(env, name)
                    for ingress in of_kind(docs, "Ingress"):
                        hosts.append(ingress["spec"]["rules"][0]["host"])
                        self.assertEqual(ingress["metadata"]["annotations"][FORCE_HTTPS], "true")
                    build = settings(env, name).get("build") or {}
                    public = re.findall(r"((?:[a-z]+://)?)([\w.-]*localtest\.me)", json.dumps([docs, build]))
                    for scheme, host in public:
                        self.assertRegex(host, rf"(^|\.){env}\.localtest\.me$")
                        self.assertNotEqual(scheme, "http://")
            for ingress in of_kind(stores(env), "Ingress"):
                hosts.append(ingress["spec"]["rules"][0]["host"])
                self.assertEqual(ingress["metadata"]["annotations"][FORCE_HTTPS], "true")
            self.assertIn(f"storage.{env}.localtest.me", hosts)
            self.assertEqual(len(hosts), len(set(hosts)))

    def test_dev_services_run_the_released_image_inside_their_own_namespace(self):
        for env in ENVIRONMENTS:
            for name in services_of(env):
                with self.subTest(env=env, service=name):
                    docs = service(env, name)
                    deployments = of_kind(docs, "Deployment")
                    pods = [(d["spec"]["template"]["spec"], f"agora-{name}:sha-1") for d in deployments]
                    pods += [(j["spec"]["template"]["spec"], f"{migration_image(name)}:sha-2") for j in of_kind(docs, "Job")]
                    self.assertEqual(len(pods), len(deployments) + (name in DB_SERVICES))
                    for pod, image in pods:
                        self.assertEqual([c["image"] for c in pod["containers"]], [f"localhost:5001/{env}/{image}"])
                    self.assertEqual({d["metadata"]["namespace"] for d in docs}, {f"agora-{env}"})

    def test_the_stores_of_dev_exist(self):
        for env in ENVIRONMENTS:
            deployed = {d["metadata"]["name"] for d in of_kind(stores(env), "Deployment")}
            self.assertEqual(deployed, {"postgres", "redpanda", "opensearch", "minio", "valkey", "flipt"})


class Staging(unittest.TestCase):
    def test_staging_has_the_limits_and_windows_of_the_e2e(self):
        standing = yq_json((WORKSPACE / "e2e/compose/standing.yaml").read_text())["services"]
        edge = yq_json((WORKSPACE / "infra/compose/services.yaml").read_text())["services"]["gateway"]["environment"]
        limits = dict(item.split("=", 1) for item in edge if "RATE_LIMIT" in item)
        self.assertEqual(len(limits), 4)
        windows = {name: {k: v for k, v in (doc.get("environment") or {}).items() if re.fullmatch(r"\d+s", v)} for name, doc in standing.items()}
        wanted = {"gateway": limits, **{name: values for name, values in windows.items() if values}}
        self.assertEqual(set(wanted), {"gateway", "identity", "listing", "order", "payment", "search-indexer"})
        for env in ("staging", "dev"):
            given = {d["metadata"]["name"]: env_of(d["spec"]["template"]["spec"]["containers"][0])
                     for name in services_of(env) for d in of_kind(service(env, name), "Deployment")}
            for name, values in wanted.items():
                with self.subTest(env=env, service=name):
                    self.assertIn(name, given)
                    self.assertEqual({k: v for k, v in given[name].items() if k in values}, values if env == "staging" else {})

    def test_staging_is_strict_and_has_no_mock_data(self):
        self.assertEqual(set(services_of("staging")), set(services_of("dev")))
        self.assertEqual(set(services_of("staging")), set(CHART_SERVICES))
        self.assertEqual(stores_of("staging"), stores_of("dev"))
        self.assertEqual(yq_json((ENVS / "staging/state.yaml").read_text()), {"running": False})
        for name in services_of("staging"):
            with self.subTest(service=name):
                for doc in of_kind(service("staging", name), "Deployment", "Job"):
                    for container in doc["spec"]["template"]["spec"]["containers"]:
                        env = env_of(container)
                        mocked = name == "payment"
                        self.assertEqual(env["ENV"], "test" if mocked else "staging")
                        if doc["kind"] == "Deployment":
                            self.assertEqual(env.get("MOCK_DATA"), "payment-provider" if mocked else None)
                        self.assertFalse({"GRPC_REFLECTION_ENABLED", *SEED} & set(env))

    def test_the_stores_of_an_environment_keep_their_data_on_claims(self):
        for env in ENVIRONMENTS:
            docs = stores(env)
            claims = {d["metadata"]["name"] for d in of_kind(docs, "PersistentVolumeClaim")}
            for store in of_kind(docs, "Deployment", "StatefulSet"):
                with self.subTest(env=env, store=store["metadata"]["name"]):
                    volumes = store["spec"]["template"]["spec"].get("volumes") or []
                    used = {v["persistentVolumeClaim"]["claimName"] for v in volumes if "persistentVolumeClaim" in v}
                    self.assertTrue(used)
                    self.assertLessEqual(used, claims)
                    self.assertEqual([v["name"] for v in volumes if "emptyDir" in v or "hostPath" in v], [])


class RequiredSettings(unittest.TestCase):
    def missing(self, env, name, root=WORKSPACE):
        return required_settings.missing(root, UNITS[name]["path"], env, name)

    def changed(self, folder, env, name, values):
        root = Path(folder)
        for path in ("infra/gitops/services", "infra/gitops/envs", "packages/go/pkg/config", f"{UNITS[name]['path']}/internal/config"):
            shutil.copytree(WORKSPACE / path, root / path)
        (root / f"infra/gitops/envs/{env}/services/{name}.yaml").write_text(json.dumps(values))
        return self.missing(env, name, root)

    def test_every_environment_has_the_settings_its_services_require(self):
        for env in ENVIRONMENTS:
            for name in services_of(env):
                with self.subTest(env=env, service=name):
                    if UNITS[name]["kind"] == "go":
                        self.assertEqual(self.missing(env, name), [])
                    container = of_kind(service(env, name), "Deployment")[0]["spec"]["template"]["spec"]["containers"][0]
                    plain, secret = required_settings.given(WORKSPACE, env, name)
                    self.assertEqual({k: str(v) for k, v in plain.items()}, env_of(container))
                    self.assertEqual(bool(secret), "envFrom" in container)

    def test_a_missing_setting_is_named(self):
        cases = [("gateway", {}, ["LOG_KEY_FP_SECRET"]),
                 ("identity", {"secrets": {"enabled": True}, "env": {"UPSTREAM_AUDIT_ADDR": None}}, ["UPSTREAM_AUDIT_ADDR"]),
                 ("identity", {"secrets": {"enabled": True}, "env": {"UPSTREAM_AUDIT_ADDR": " "}}, ["UPSTREAM_AUDIT_ADDR"]),
                 ("promotion", {"secrets": {"enabled": True, "keys": ["DATABASE_URL"]}}, ["ERASURE_TOMBSTONE_SECRET"])]
        for name, values, want in cases:
            with self.subTest(service=name, values=values), tempfile.TemporaryDirectory() as tmp:
                self.assertEqual(self.changed(tmp, "staging", name, values), want)

    def test_a_key_of_the_strict_mode_counts_only_in_a_strict_environment(self):
        for env, want in (("dev", []), ("staging", ["LOG_KEY_FP_SECRET"])):
            with self.subTest(env=env), tempfile.TemporaryDirectory() as tmp:
                self.assertEqual(self.changed(tmp, env, "gateway", {}), want)


class Secrets(unittest.TestCase):
    def copy(self, folder):
        root = Path(folder) / "copy"
        shutil.copytree(WORKSPACE / "infra/cluster", root / "infra/cluster")
        for part in ("services", "envs"):
            shutil.copytree(ROOT / part, root / "infra/gitops" / part)
        shutil.copy(WORKSPACE / "units.yaml", root)
        return root

    def test_the_secrets_of_dev_are_named_not_committed(self):
        for env in ENVIRONMENTS:
            for name in set(services_of(env)) & set(DB_SERVICES):
                with self.subTest(env=env, service=name):
                    docs = service(env, name)
                    for kind, secret in (("Deployment", "env"), ("Job", "migrate")):
                        container = of_kind(docs, kind)[0]["spec"]["template"]["spec"]["containers"][0]
                        self.assertEqual(container["envFrom"], [{"secretRef": {"name": f"{name}-{secret}"}}])
                        self.assertFalse({"DATABASE_URL", "JWT_PRIVATE_KEY", *SEED} & set(env_of(container)))
        committed = "".join(p.read_text() for p in ENVS.rglob("*.yaml"))
        self.assertNotIn("PRIVATE KEY", committed)
        self.assertNotIn("postgres://", committed)

    def test_the_secrets_of_dev_are_generated_once(self):
        with tempfile.TemporaryDirectory() as tmp:
            cluster = FakeCluster(tmp)
            runs = []
            for _ in range(2):
                res = cluster.run("env-secrets.sh", "dev")
                self.assertEqual(res.returncode, 0, res.stderr)
                runs.append(cluster.secrets("agora-dev"))
            shown = cluster.shown()
        first, second = runs
        read = {e["secretRef"]["name"] for name in services_of("dev") for d in of_kind(service("dev", name), "Deployment", "Job")
                for c in d["spec"]["template"]["spec"]["containers"] for e in c.get("envFrom", [])}
        own = {name.removesuffix("-env") for name in read if name.endswith("-env")}
        want = {f"{name}-env/{key}" for name in own
                for key in baseline(name)["secrets"]["keys"] + settings("dev", name)["secrets"].get("extraKeys", [])}
        want |= {f"{name}/DATABASE_URL" for name in read if name.endswith("-migrate")} | {f"postgres-passwords/{key}" for key in DATABASE_KEYS}
        want |= {f"minio-credentials/{key}" for key in MINIO_KEYS}
        self.assertEqual(set(first), want)
        self.assertLessEqual({f"identity-env/{key}" for key in SEED}, set(first))
        random = [value for name, value in first.items()
                  if name.endswith(("/ERASURE_TOMBSTONE_SECRET", "/LOG_KEY_FP_SECRET", "/REFRESH_TOKEN_HMAC_SECRET", "/SEED_ADMIN_PASSWORD"))]
        self.assertGreaterEqual(len(random), 6)
        self.assertEqual(len(set(random)), len(random))
        for value in random:
            self.assertRegex(value, r"\A[0-9a-f]{64}\Z")
        self.assertIn("PRIVATE KEY", first["identity-env/JWT_PRIVATE_KEY"])
        self.assertEqual((first["identity-env/JWT_KID"], first["identity-env/SEED_ADMIN_ENABLED"]), ("dev", "true"))
        self.assertEqual(second, first)
        for name, value in first.items():
            key = name.partition("/")[2]
            if key in STORAGE:
                self.assertEqual(value, first[f"minio-credentials/{STORAGE[key]}"])
            if not name.endswith(("/JWT_KID", "/SEED_ADMIN_ENABLED")):
                self.assertNotIn(value.strip(), shown, name)
                self.assertNotIn(base64.b64encode(value.encode()).decode(), shown, name)

    def with_keys(self, folder, stores, keys):
        root = self.copy(folder)
        env = root / "infra/gitops/envs/other"
        (env / "services").mkdir(parents=True)
        (env / "stores.yaml").write_text(f"stores: '{{{stores}}}'\n")
        (env / "services/audit.yaml").write_text(json.dumps({"secrets": {"enabled": True, "extraKeys": keys}}))
        return FakeCluster(folder, root / "infra/cluster")

    def test_the_services_and_minio_share_the_generated_credentials(self):
        keys = [*STORAGE, "AUTH_API_KEYS", "MOCK_PROVIDER_SECRET", "GA4_USER_ID_HMAC_KEY", "GA4_API_SECRET"]
        with tempfile.TemporaryDirectory() as tmp:
            cluster = self.with_keys(tmp, "infra/minio.yaml", keys)
            runs = []
            for _ in range(2):
                res = cluster.run("env-secrets.sh", "other")
                self.assertEqual(res.returncode, 0, res.stderr)
                runs.append(cluster.secrets("agora-other"))
            shown = cluster.shown()
        first, second = runs
        self.assertEqual(second, first)
        self.assertRegex(first["minio-credentials/MINIO_KMS_SECRET_KEY"], KMS_KEY)
        self.assertRegex(first["audit-env/AUTH_API_KEYS"], r"\Anobody::[0-9a-f]{64}\Z")
        random = [first[f"audit-env/{key}"] for key in keys if key != "AUTH_API_KEYS"]
        self.assertEqual(len(set(random)), len(random))
        for value in random:
            self.assertRegex(value, r"\A[0-9a-f]{64}\Z")
        for key, source in STORAGE.items():
            self.assertEqual(first[f"audit-env/{key}"], first[f"minio-credentials/{source}"])
        for value in [first[f"audit-env/{key}"] for key in keys] + [first["minio-credentials/MINIO_KMS_SECRET_KEY"]]:
            self.assertNotIn(value, shown)

    def test_an_environment_without_minio_gets_no_credentials_for_it(self):
        with tempfile.TemporaryDirectory() as tmp:
            cluster = self.with_keys(tmp, "infra/redpanda.yaml", [])
            res = cluster.run("env-secrets.sh", "other")
            self.assertEqual(res.returncode, 0, res.stderr)
            self.assertFalse([k for k in cluster.secrets("agora-other") if k.startswith("minio-credentials/")])
        with tempfile.TemporaryDirectory() as tmp:
            res = self.with_keys(tmp, "infra/redpanda.yaml", list(STORAGE)).run("env-secrets.sh", "other")
            self.assertNotEqual(res.returncode, 0)
            self.assertIn("audit-env/STORAGE_ACCESS_KEY", res.stderr)

    def test_a_new_folder_gets_its_own_secrets(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = self.copy(tmp)
            shutil.copytree(root / "infra/gitops/envs/dev", root / "infra/gitops/envs/other")
            cluster = FakeCluster(tmp, root / "infra/cluster")
            for env in ("dev", "other"):
                res = cluster.run("env-secrets.sh", env)
                self.assertEqual(res.returncode, 0, res.stderr)
            dev, other = cluster.secrets("agora-dev"), cluster.secrets("agora-other")
        self.assertEqual(set(dev), set(other))
        self.assertEqual([k for k in dev if dev[k] == other[k]], ["identity-env/SEED_ADMIN_ENABLED"])

    def generated(self, *envs):
        with tempfile.TemporaryDirectory() as tmp:
            cluster = FakeCluster(tmp)
            for env in envs:
                res = cluster.run("env-secrets.sh", env)
                self.assertEqual(res.returncode, 0, res.stderr)
            return [cluster.secrets(f"agora-{env}") for env in envs]

    def test_staging_shares_no_secret_with_dev(self):
        dev, staging = self.generated("dev", "staging")
        self.assertIn("gateway-env/LOG_KEY_FP_SECRET", staging)
        self.assertLessEqual({f"identity-env/{key}" for key in SEED}, set(staging))
        self.assertEqual({k for k in staging if staging[k] in dev.values()}, {"identity-env/SEED_ADMIN_ENABLED"})
        self.assertEqual(staging["identity-env/JWT_KID"], "staging")

    def test_a_pod_uses_only_secrets_of_its_own_environment(self):
        def named(node):
            if isinstance(node, list):
                return set().union(*map(named, node))
            if not isinstance(node, dict):
                return set()
            own = {node[key]["name"] for key in ("secretRef", "secretKeyRef") if key in node}
            return own | ({node["secretName"]} if "secretName" in node else set()) | set().union(*map(named, node.values()))

        for env, secrets in zip(ENVIRONMENTS, self.generated(*ENVIRONMENTS)):
            exist = {name.partition("/")[0] for name in secrets}
            with self.subTest(env=env):
                docs = [d for name in services_of(env) for d in service(env, name)] + stores(env)
                self.assertEqual({d["metadata"].get("namespace", f"agora-{env}") for d in docs}, {f"agora-{env}"})
                self.assertFalse([d["kind"] for d in docs if "Role" in d["kind"] or d["kind"] in ("Secret", "Namespace")])
                self.assertIn("postgres-passwords", named(docs))
                self.assertLessEqual(named(docs), exist)

    def test_a_key_that_nobody_can_generate_is_named(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = self.copy(tmp)
            for name in ("audit", "referral"):
                file = root / f"infra/gitops/envs/dev/services/{name}.yaml"
                file.write_text("secrets: { enabled: true, extraKeys: [%s_PARTNER_KEY] }\n" % name.upper())
            cluster = FakeCluster(tmp, root / "infra/cluster")
            res = cluster.run("env-secrets.sh", "dev")
            self.assertNotEqual(res.returncode, 0)
            self.assertIn("audit-env/AUDIT_PARTNER_KEY", res.stderr)
            self.assertIn("referral-env/REFERRAL_PARTNER_KEY", res.stderr)
            self.assertNotIn("identity-env/JWT_KID", cluster.secrets("agora-dev"))
            file = cluster.store / "agora-dev/audit-env"
            file.write_text(json.dumps({**json.loads(file.read_text()), "AUDIT_PARTNER_KEY": "eA=="}))
            res = cluster.run("env-secrets.sh", "dev")
            self.assertNotEqual(res.returncode, 0)
            self.assertNotIn("AUDIT_PARTNER_KEY", res.stderr)
            self.assertIn("referral-env/REFERRAL_PARTNER_KEY", res.stderr)

    def test_an_unknown_environment_gets_no_secrets(self):
        for args in ((), ("e2e",), ("nowhere",)):
            with self.subTest(args=args), tempfile.TemporaryDirectory() as tmp:
                cluster = FakeCluster(tmp)
                self.assertNotEqual(cluster.run("env-secrets.sh", *args).returncode, 0)
                self.assertEqual(list(cluster.store.iterdir()), [])

    def test_the_admin_seed_is_named_by_the_environments_only(self):
        named = {(env, name) for env in ENVIRONMENTS for name in services_of(env)
                 if SEED & set((settings(env, name).get("secrets") or {}).get("extraKeys") or [])}
        self.assertEqual(named, {(env, "identity") for env in ENVIRONMENTS})
        for name in CHART_SERVICES:
            self.assertFalse(SEED & set((baseline(name).get("secrets") or {}).get("keys") or []), name)

    def test_the_secrets_exist_before_the_first_sync(self):
        plan = subprocess.run(["make", "-n", "-C", str(CLUSTER), "cluster-up"], capture_output=True, text=True, check=True).stdout
        self.assertLess(plan.index("env-secrets.sh"), plan.index("environments-root-app.yaml"))
        self.assertIn("gitops/envs/*/stores.yaml", plan)


if __name__ == "__main__":
    unittest.main()
