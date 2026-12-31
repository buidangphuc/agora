import contextlib
import json
import os
import secrets
import signal
import socket
import ssl
import subprocess
import sys
import time
import urllib.error
import urllib.request
import uuid
from pathlib import Path

import yaml

from envlib import builds, compose, core, ports, state

OVERLAY_SUFFIX = ".override.yaml"
PROFILE_MARKS = dict.fromkeys(("needs_langfuse", "langfuse"), ("langfuse", ["langfuse-web", "langfuse-worker"]))
NEXT_DEV_MARK = "needs_next_dev"
NEXT_DEV_WAIT = 180
GA4_USER_ID_KEY = "E2E_GA4_USER_ID_HMAC_KEY"
NO_TESTS = 5
RECONNECT_WAIT = 30
LOGIN_RPC = "platform.identity.v1.AuthService/Login"
QUICK_ANSWER = 1.0
E2E_CONTAINERS = {
    "GATEWAY": "gateway", "IDENTITY": "identity", "LISTING": "listing", "PAYMENT": "payment", "FRONTEND": "buyer", "AUDIT": "audit",
    "AI": "ai", "NOTIFICATION": "notification", "SEARCH": "search", "ORDER": "order", "VERIFICATION": "verification",
    "ANALYTICS": "analytics", "SELLER": "seller", "EVAL": "eval",
}
E2E_IMAGES = {
    "IDENTITY": "identity", "IDENTITY_BOOT": "identity", "GATEWAY_BOOT": "gateway", "PAYMENT_BOOT": "payment", "SEARCH_BOOT": "search",
    "TS": "search", "ANALYTICS": "analytics", "RECSYS": "recsys", "FEATURESTORE": "featurestore",
    "ORDER_BOOT": "order", "FORECAST": "forecast",
}

WINDOWS = {
    "order": ("RETURN_WINDOW",), "referral": ("REFERRAL_RELEASE_SWEEP_INTERVAL",),
    "identity": ("ACCOUNT_DELETION_CANCEL_WINDOW", "ACCOUNT_ERASURE_SWEEP_INTERVAL"),
}


def e2e_exports(st):
    core.unit_map(st["src"])
    services = compose.config(st["src"], st.get("overlays", []))
    pm = {int(k): v for k, v in st.get("ports", {}).items()}
    port = lambda p: pm.get(p, p)
    P = st["project"]
    e = {
        "AGORA_ENV": st["env"], "HEADLESS": "true", "BASE_URL": f"http://localhost:{port(3000)}", "GATEWAY_URL": f"http://localhost:{port(8080)}",
        "KAFKA_BROKERS": f"127.0.0.1:{port(19092)}",
        "SELLER_BASE_URL": f"http://localhost:{port(3001)}", "ADMIN_BASE_URL": f"http://localhost:{port(3002)}", "SHIPPING_BASE_URL": f"http://localhost:{port(3004)}", "FLIPT_URL": f"http://localhost:{port(8083)}",
        "AI_URL": f"http://localhost:{port(8001)}", "PROMETHEUS_URL": f"http://localhost:{port(9090)}",
        "MLFLOW_URL": f"http://localhost:{port(5050)}", "MINIO_URL": f"http://localhost:{port(9000)}",
        "SRM_OPENSEARCH_URL": f"http://localhost:{port(9200)}", "QDRANT_URL": f"http://localhost:{port(6333)}",
        "STACK_NETWORK": f"{P}_default", "MODELREGISTRY_COMPOSE_PROJECT": P, "UIF_COMPOSE_PROJECT": P,
        "DC_WRAPPER": str(compose.write_dc_wrapper(st)), "WAREHOUSE_DB_PATH": "/data/analytics.duckdb",
        "ANALYTICS_VOLUME": f"{P}_analytics_data", "FSM_ANALYTICS_VOLUME": f"{P}_analytics_data",
        "FEATURESTORE_VOLUME": f"{P}_featurestore_data",
    }
    e.update({"KYC_S3_ENDPOINT": f"http://localhost:{port(9000)}", "AUE_REDIS_PORT": str(port(6379)),
              "GA4_RELAY_GRPC_ADDR": f"localhost:{port(50059)}", "MODELSERVE_URL": f"http://localhost:{port(18100)}",
              "TEI_FAKE_URL": f"http://localhost:{port(18110)}", "LLM_FAKE_URL": f"http://localhost:{port(18099)}", "SEARCH_BOOT_OPENSEARCH_URL": f"http://host.docker.internal:{port(9200)}"})
    e.update({"GRAFANA_URL": f"http://localhost:{port(3003)}", "LANGFUSE_URL": f"http://localhost:{port(3030)}",
              "EVAL_GRPC_ADDR": f"127.0.0.1:{port(50067)}", "EVAL_METRICS_URL": f"http://127.0.0.1:{port(18067)}/metrics",
              "EVAL_HEALTH_URL": f"http://127.0.0.1:{port(18067)}/healthz"})
    e["FSM_REDIS_PORT"] = str(port(6379))
    e.update(compose.host_env(st))
    c = lambda n: compose.container(st, n)
    for k in ("POSTGRES", "PLP_POSTGRES", "OIC_INV_POSTGRES", "AUDIT_POSTGRES", "KYC_POSTGRES", "BCO_POSTGRES", "BDL_POSTGRES"):
        e[f"{k}_CONTAINER"] = c("postgres")
    for k in ("REDPANDA", "PLP_REDPANDA"):
        e[f"{k}_CONTAINER"] = c("redpanda")
    e.update({"REDIS_CONTAINER": c("redis"), "JAEGER_CONTAINER": c("jaeger"), "MS_ROUTER_CONTAINER": c("modelserve"),
              "MLFLOW_CONTAINER": c("mlflow"), "GA4_RELAY_CONTAINER": c("ga4-relay"),
              "FLIPT_CONTAINER": c("flipt"), "KYC_MINIO_CONTAINER": c("minio"),
              "GRAFANA_CONTAINER": c("grafana"), "SEARCH_INDEXER_CONTAINER": c("search-indexer")})
    e.update({f"{knob}_CONTAINER": c(core.runtime(uid)) for knob, uid in E2E_CONTAINERS.items()})
    e.update({f"{knob}_IMAGE": builds.unit_image(st, services, uid) for knob, uid in E2E_IMAGES.items()})
    for n in builds.unit_services(services):
        k = n.upper().replace("-", "_")
        for pre in ("PLP", "OIC_INV"):
            e[f"{pre}_{k}_CONTAINER"] = c(n)
            e[f"{pre}_{k}_IMAGE"] = builds.image_ref(st, services, n)
        e[f"UIF_{k}_CONTAINER"] = c(n)
    e.update({n: v for name, names in WINDOWS.items() for n in names if (v := (services.get(name, {}).get("environment") or {}).get(n))})
    e["RECOMMENDATIONS_TRAINED"] = os.environ.get("RECOMMENDATIONS_TRAINED", "false")
    return e


def login_seconds(url, authority=None):
    body = json.dumps({"identifier": f"ready-{uuid.uuid4().hex}", "password": "not-a-real-password"}).encode()
    req = urllib.request.Request(f"{url}/{LOGIN_RPC}", data=body, method="POST", headers={"Content-Type": "application/json"})
    context = ssl.create_default_context(cafile=authority) if authority else None
    t0 = time.monotonic()
    try:
        with urllib.request.urlopen(req, timeout=10, context=context):
            pass
    except urllib.error.HTTPError as e:
        if e.code != 401:
            return None
    except (urllib.error.URLError, OSError):
        return None
    return time.monotonic() - t0


def wait_ready(st, timeout=180):
    if core.runtime("identity") not in st.get("services", [core.runtime("identity")]):
        return
    url = f"http://localhost:{(st.get('ports') or {}).get('8080', 8080)}"
    end, quick, last = time.time() + timeout, 0, None
    while quick < 3:
        last = login_seconds(url)
        quick = quick + 1 if last is not None and last < QUICK_ANSWER else 0
        if quick == 0 and time.time() >= end:
            answer = "no answer" if last is None else f"last answer after {last:.1f}s"
            sys.exit(f"agora-env: env {st['env']} is too slow to test after {timeout}s ({answer}); see its containers and the load of the machine")
        time.sleep(1)


def check_testable(st):
    if st.get("ready") is False:
        sys.exit(f"agora-env: the last `up` of env {st['env']} did not finish; run it again (`--no-build` if the images are built)")
    moved = {p: host for p, host in (st.get("ports") or {}).items() if host != ports.feature_port(int(p), st["slot"])} if st.get("slot") is not None else {}
    if moved:
        sys.exit(f"agora-env: env {st['env']} was started with another port table; run `down` and `up` again")


def run_pytest(st, wt, args, quiet=False, extra=None):
    py = e2e_python(wt)
    env = {**os.environ, **e2e_exports(st), **(extra or {})}
    e2e = wt / core.unit_map(wt).path("e2e")
    out_to = subprocess.DEVNULL if quiet else None
    return subprocess.run([str(py), "-m", "pytest", "-q", "-p", "no:cacheprovider", *args], cwd=e2e, env=env, stdout=out_to).returncode


def overlay_marks(src):
    root = Path(src) / core.unit_map(src).path("e2e") / "compose"
    names = sorted(p.name for p in root.glob(f"*{OVERLAY_SUFFIX}"))
    return {"overlay_" + n.removesuffix(OVERLAY_SUFFIX).replace("-", "_"): p for n, p in zip(names, compose.overlay_paths(names))}


def split_marker(args):
    rest, expr = [], ""
    it = iter(args)
    for x in it:
        if x == "-m":
            expr = next(it, "")
        else:
            rest.append(x)
    return rest, expr


def both(expr, mark):
    return f"({expr}) and ({mark})" if expr else mark


def overlay_stages(needed):
    stages = []
    for mark, services in needed.items():
        stage = next((s for s in stages if not any(services & taken for taken in s.values())), None)
        if stage is None:
            stages.append(stage := {})
        stage[mark] = services
    return stages


def recreate(st, services):
    if st.get("ports"):
        resolved = compose.config(st["src"], st["overlays"])
        pm = ports.port_map(resolved, st["slot"])
        st["ports"] = {str(k): v for k, v in pm.items()}
        override = compose.make_override(st["env"], resolved, st["owners"], pm)
        (state.state_dir(st["env"]) / "override.yaml").write_text(yaml.dump(override, sort_keys=False))
    compose.write_dc_wrapper(st)
    compose.compose(st, "up", "-d", "--no-build", "--no-deps", "--wait", *services)
    compose.compose(st, "restart", core.runtime("gateway"), capture=True)
    core.wait_http(f"http://localhost:{st.get('ports', {}).get('8080', 8080)}/healthz")


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


@contextlib.contextmanager
def next_dev(st, wt):
    app = core.unit_map(wt).path("buyer")
    builds.gen_stubs(wt, app)
    url, gateway = f"http://localhost:{free_port()}", f"http://localhost:{st.get('ports', {}).get('8080', 8080)}"
    env = {**os.environ, "GATEWAY_URL": gateway, "NEXT_PUBLIC_GATEWAY_URL": gateway}
    log = state.state_dir(st["env"]) / "next-dev.log"
    log.parent.mkdir(parents=True, exist_ok=True)
    with log.open("w") as f:
        server = subprocess.Popen(["npm", "run", "dev", "--", "-p", url.rsplit(":", 1)[1]], cwd=wt / app, env=env, stdout=f, stderr=f, start_new_session=True)
    try:
        if not core.wait_http(f"{url}/dev/ui", NEXT_DEV_WAIT):
            sys.exit(f"agora-env: next dev did not answer on {url}/dev/ui, see {log}")
        yield url
    finally:
        with contextlib.suppress(ProcessLookupError):
            os.killpg(server.pid, signal.SIGTERM)
        server.wait(timeout=30)


def e2e_with_overlays(st, wt, args):
    os.environ[GA4_USER_ID_KEY] = os.environ.get(GA4_USER_ID_KEY) or secrets.token_hex(32)
    paths, expr = split_marker(args)
    files = overlay_marks(st["src"])
    selects = lambda mark: run_pytest(st, wt, [*paths, "--collect-only", "-m", both(expr, mark)], quiet=True) != NO_TESTS
    before = compose.running_services(st)
    for mark, (profile, services) in PROFILE_MARKS.items():
        if selects(mark) and not set(services) <= before:
            compose.compose(st, "--profile", profile, "up", "-d", "--wait", *services)
    try:
        codes = [run_pytest(st, wt, [*paths, "-m", both(expr, f"not ({' or '.join([*files, NEXT_DEV_MARK])})")])]
        codes += run_overlay_stages(st, wt, paths, expr, {m: f for m, f in files.items() if selects(m)})
        if selects(NEXT_DEV_MARK):
            with next_dev(st, wt) as url:
                codes.append(run_pytest(st, wt, [*paths, "-m", both(expr, NEXT_DEV_MARK)], extra={"BASE_URL": url}))
    finally:
        started = sorted(compose.running_services(st) - before)
        if started:
            compose.compose(st, "--profile", "*", "stop", *started)
    ran = [c for c in codes if c != NO_TESTS]
    return max(ran) if ran else NO_TESTS


def run_overlay_stages(st, wt, paths, expr, files):
    running, codes = compose.running_services(st), []
    needed = {m: set(yaml.safe_load((Path(st["src"]) / f).read_text())["services"]) & running for m, f in files.items()}
    for stage in overlay_stages(needed):
        services = sorted(set().union(*stage.values()))
        layered = {**st, "overlays": compose.merge_overlays(st.get("overlays"), [files[m] for m in stage])}
        print(f"agora-env: overlays {', '.join(files[m] for m in stage)} on {', '.join(services)}", flush=True)
        try:
            recreate(layered, services)
            codes.append(run_pytest(layered, wt, [*paths, "-m", both(expr, " or ".join(stage))]))
        finally:
            recreate(dict(st), services)
    if codes:
        time.sleep(RECONNECT_WAIT)
    return codes


def e2e_python(wt):
    main_tree = Path(core.out(["git", "rev-parse", "--path-format=absolute", "--git-common-dir"], cwd=core.REPO).strip()).parent
    cands = [Path(os.environ["AGORA_E2E_PYTHON"])] if os.environ.get("AGORA_E2E_PYTHON") else []
    cands += [r / core.unit_map(wt).path("e2e") / ".venv" / "bin" / "python" for r in (wt, core.REPO, main_tree)]
    py = next((c for c in cands if c.exists()), None)
    if not py:
        sys.exit("agora-env: no venv found in the e2e unit (set AGORA_E2E_PYTHON)")
    return py


def e2e_paths(args):
    return [x.removeprefix(f"{core.unit_map().path('e2e')}/") for x in args]
