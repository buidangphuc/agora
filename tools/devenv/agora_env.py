#!/usr/bin/env python3
import argparse
import contextlib
import fcntl
import fnmatch
import json
import os
import re
import secrets
import shutil
import signal
import socket
import subprocess
import sys
import tarfile
import tempfile
import time
import urllib.error
import urllib.request
import uuid
from pathlib import Path

import yaml

REPO = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(REPO / "tools" / "asdlc"))
import units  # noqa: E402

import gitea  # noqa: E402

STATE_ROOT = Path(os.environ.get("AGORA_ENV_HOME", Path.home() / ".cache" / "agora-env"))
MAIN = "main"
MAIN_PROJECT = "agora"
MAIN_TAG = "local"
OVERLAYS = ["standing.yaml"]
PREVIEW_OVERLAYS = ["preview.yaml"]
OVERLAY_SUFFIX = ".override.yaml"
PROFILE_MARKS = dict.fromkeys(("needs_langfuse", "langfuse"), ("langfuse", ["langfuse-web", "langfuse-worker"]))
NEXT_DEV_MARK = "needs_next_dev"
NEXT_DEV_WAIT = 180
GA4_USER_ID_KEY = "E2E_GA4_USER_ID_HMAC_KEY"
NO_TESTS = 5
BASE_REF = "origin/main"
MAIN_INFRA = ["postgres", "redpanda", "redis"]
NOT_DEPS = {"TRUSTED_PROXIES", "CORS_ORIGINS", "JAEGER_UI_URL", "BUYER_APP_URL"}
OPTIONAL_HOSTS = {"otel-collector", "jaeger", "prometheus", "grafana", "kafka-ui"}
GATEWAY_FANOUT = re.compile(r"^UPSTREAM_")
FRONTEND_ARGS = {
    "buyer": {"NEXT_PUBLIC_GTM_ID": "GTM-E2E0001", "NEXT_PUBLIC_GATEWAY_URL": "gw", "NEXT_PUBLIC_MEDIA_BASE_URL": "media", "NEXT_PUBLIC_SELLER_APP_URL": "seller", "NEXT_PUBLIC_SITE_URL": "buyer"},
    "seller": {"NEXT_PUBLIC_GATEWAY_URL": "gw", "NEXT_PUBLIC_MEDIA_BASE_URL": "media", "NEXT_PUBLIC_BUYER_APP_URL": "buyer"},
    "admin": {"NEXT_PUBLIC_GATEWAY_URL": "gw"},
}
FRONTEND_ORIGINS = {
    "buyer": {"NEXT_PUBLIC_BUYER_APP_URL": 3000},
    "seller": {"NEXT_PUBLIC_SELLER_APP_URL": 3001},
}
CODE_DEFAULTS = {
    "listing": {"STORAGE_ENDPOINT": "localhost:9000", "STORAGE_PUBLIC_BASE_URL": "http://localhost:9000/listing-images"},
    "notification": {"BUYER_APP_URL": "http://localhost:3000"},
}
RPK_BROKERS = "127.0.0.1:9092"
UP_RETRY_WAIT = 10
RECONNECT_WAIT = 30
SLOTS = 10
PORT_BASE = 20000
GA4_MOCK = 18120
PORTS = (
    3000, 3001, 3002, 3003, 3030, 4317, 4318, 5050, 5432, 6333, 6334, 6379, 8001, 8080, 8083, 8088, 8889, 9000, 9001, 9090,
    9200, 9644, 16686, 18067, 18099, 18100, 18110, GA4_MOCK, 19092, 50059, 50060, 50067,
)
JOB_PROFILES = {"jobs", "featurestore", "forecast"}
LOGIN_RPC = "platform.identity.v1.AuthService/Login"
QUICK_ANSWER = 1.0
RECSYS_E2E = ("*rgp*", "*recsys*", "*recommend*")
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
_MAPS = {}
_TREE = REPO


def unit_map(src=None):
    global _TREE
    if src is not None:
        _TREE = Path(src).resolve()
    if _TREE not in _MAPS:
        try:
            loaded = units.load(_TREE)
        except units.UnitMapError as e:
            sys.exit(f"agora-env: {e}")
        if errs := loaded.path_errors():
            sys.exit("agora-env: " + "\n".join(errs))
        _MAPS[_TREE] = loaded
    return _MAPS[_TREE]


def runtime(uid):
    return unit_map().unit(uid).name


def overlay_paths(names):
    return [f"{unit_map().path('e2e')}/compose/{o}" for o in names]


def default_overlays():
    return overlay_paths(OVERLAYS)


def preview_overlays():
    return overlay_paths(PREVIEW_OVERLAYS)


def recsys_services():
    return [runtime("recsys"), "mlflow"]


def image_re():
    images = "|".join(re.escape(i) for u in unit_map().units.values() for i in u.images)
    return re.compile(rf"^(?:agora-[a-z0-9-]+|(?:{images})(?:-[a-z0-9-]+)?)$")


def for_service(table, name):
    unit = unit_map().by_name(name)
    return table.get(unit.final_id, {}) if unit else {}


def is_frontend(name):
    unit = unit_map().by_name(name)
    return unit is not None and unit.kind == "web"


class Tagged:
    def __init__(self, tag, value):
        self.tag = tag
        self.value = value


yaml.add_representer(Tagged, lambda d, x: d.represent_sequence(x.tag, x.value))


def run(cmd, cwd=None, check=True, capture=False, env=None):
    res = subprocess.run(cmd, cwd=cwd, text=True, capture_output=capture, env=env)
    if check and res.returncode != 0:
        msg = (res.stderr or res.stdout or "").strip() if capture else ""
        sys.exit(f"agora-env: failed: {' '.join(map(str, cmd))}\n{msg}")
    return res


def out(cmd, cwd=None):
    return run(cmd, cwd=cwd, capture=True).stdout


def slug(name):
    s = re.sub(r"^(feat|fix|chore|asdlc|docs|refactor)/", "", name.strip())
    s = re.sub(r"[^a-z0-9-]+", "-", s.lower()).strip("-")
    if not s:
        sys.exit("agora-env: empty env name")
    return s


def state_dir(env):
    return STATE_ROOT / env


def load_state(env):
    p = state_dir(env) / "state.json"
    if not p.exists():
        sys.exit(f"agora-env: no env {env!r} (run `up` first)")
    return json.loads(p.read_text())


def save_state(st):
    d = state_dir(st["env"])
    d.mkdir(parents=True, exist_ok=True)
    tmp = d / "state.json.tmp"
    tmp.write_text(json.dumps(st, indent=2) + "\n")
    tmp.replace(d / "state.json")


@contextlib.contextmanager
def file_lock(name, mode):
    STATE_ROOT.mkdir(parents=True, exist_ok=True)
    with (STATE_ROOT / f"{name}.lock").open("a+") as f:
        fcntl.flock(f, mode)
        yield f


@contextlib.contextmanager
def env_lock(env, what, shared=False):
    try:
        with file_lock(f"env-{env}", (fcntl.LOCK_SH if shared else fcntl.LOCK_EX) | fcntl.LOCK_NB) as f:
            if not shared:
                f.truncate(0)
            f.write(f"{what}, pid {os.getpid()}, since {time.strftime('%H:%M:%S')}\n")
            f.flush()
            yield
    except BlockingIOError:
        lines = (STATE_ROOT / f"env-{env}.lock").read_text().splitlines()
        sys.exit(f"agora-env: env {env} is in use ({'; '.join(x for x in lines if alive(x)) or 'holder unknown'})")


def alive(holder):
    pid = re.search(r"pid (\d+)", holder)
    try:
        os.kill(int(pid[1]), 0)
    except (TypeError, ProcessLookupError):
        return False
    except PermissionError:
        return True
    return True


def compose_files(st):
    files = ["compose.yaml", *st.get("overlays", [])]
    if st["env"] != MAIN:
        files.append(str(state_dir(st["env"]) / "override.yaml"))
    return [a for f in files for a in ("-f", f)]


def host_env(st):
    if st["env"] == MAIN or st.get("slot") is None:
        return {}
    return {"GA4_MOCK_PORT": str(feature_port(GA4_MOCK, st["slot"])), "EVAL_ANALYTICS_EXPORT_HOST_DIR": str(state_dir(st["env"]) / "eval-export")}


def compose(st, *args, check=True, capture=False):
    return run(["docker", "compose", "-p", st["project"], *compose_files(st), *args], cwd=st["src"], check=check, capture=capture,
               env={**os.environ, **host_env(st)})


def compose_up(st, services, retry_wait=UP_RETRY_WAIT):
    if compose(st, "up", "-d", "--no-build", *services, check=False).returncode == 0:
        return
    print(f"agora-env: compose up failed, retrying once in {retry_wait}s", file=sys.stderr)
    time.sleep(retry_wait)
    compose(st, "up", "-d", "--no-build", *services)


def config(src, overlays):
    files = [a for f in ["compose.yaml", *overlays] for a in ("-f", f)]
    raw = out(["docker", "compose", *files, "--profile", "*", "config", "--format", "json"], cwd=src)
    return json.loads(raw)["services"]


def base_image(svc):
    return (svc.get("image") or "").rsplit(":", 1)[0]


def build_dir(src, svc):
    b = svc.get("build")
    if not b:
        return None
    unit_dir = (b.get("args") or {}).get("UNIT")
    if unit_dir:
        return unit_dir
    ctx = Path(b["context"]).resolve()
    df = Path(b.get("dockerfile", "Dockerfile"))
    target = (ctx / df).parent if ctx == Path(src).resolve() else ctx
    try:
        return target.relative_to(Path(src).resolve()).as_posix()
    except ValueError:
        return None


def builder_of(services):
    by_image = {}
    for name, s in services.items():
        if s.get("build"):
            by_image[base_image(s)] = name
    return by_image


def image_users(services, builder):
    img = base_image(services[builder])
    return sorted(n for n, s in services.items() if base_image(s) == img)


def publishers(services):
    return {int(str(p["published"]).split("-")[0]): name
            for name, s in services.items() for p in (s.get("ports") or []) if p.get("published")}


def deps_of(name, svc, hosts, with_optional, published=None):
    declared = set((svc.get("depends_on") or {}).keys())
    found = set()
    env = {**for_service(CODE_DEFAULTS, name), **(svc.get("environment") or {})}
    for k, v in env.items():
        if k in NOT_DEPS or v is None:
            continue
        if name == runtime("gateway") and GATEWAY_FANOUT.match(k):
            continue
        for h in hosts:
            if re.search(rf"(?<![\w.-]){re.escape(h)}(?=[:/,]|$)", str(v)):
                found.add(h)
        for port in re.findall(r"(?<![\w.-])(?:localhost|127\.0\.0\.1):(\d+)", str(v)):
            if int(port) in (published or {}):
                found.add(published[int(port)])
    if not with_optional:
        found = {h for h in found if not hosts[h].get("profiles")}
    found |= declared
    if not with_optional:
        found -= OPTIONAL_HOSTS
    found.discard(name)
    return found


def closure(services, start, with_optional=False):
    published = publishers(services)
    seen, todo = set(), list(start)
    while todo:
        n = todo.pop()
        if n in seen or n not in services:
            continue
        seen.add(n)
        todo.extend(deps_of(n, services[n], services, with_optional, published) - seen)
        if f"{n}-init" in services:
            todo.append(f"{n}-init")
    return seen


def owners_from_slices(path):
    doc = yaml.safe_load(Path(path).read_text())
    contracts = unit_map().unit("contracts")
    return sorted({s["owner"] for s in doc.get("slices", []) if s.get("owner") and unit_map().find(s["owner"]) is not contracts})


def slice_e2e_refs(src, sid):
    if not sid:
        return set()
    dirs = [Path(src) / "openspec" / "changes" / sid, *(Path(src) / "openspec" / "changes" / "archive").glob(f"*-{sid}")]
    ref = re.compile(re.escape(unit_map(src).path("e2e")) + r"/tests/e2e/[\w./-]+")
    return {m for d in dirs for f in d.rglob("*.md") for m in ref.findall(f.read_text())}


def slice_extras(path, src):
    extra = set()
    for s in yaml.safe_load(Path(path).read_text()).get("slices", []):
        keys = {s.get("id", ""), *s.get("e2e", []), *slice_e2e_refs(src, s.get("id", ""))}
        owned = unit_map().find(s.get("owner") or "") is unit_map().unit("recsys")
        if owned or any(fnmatch.fnmatch(k, pat) for k in keys for pat in RECSYS_E2E):
            extra.update(recsys_services())
    return extra


def merge_overlays(prev, extra):
    merged = []
    for o in [*(default_overlays() if prev is None else prev), *(extra or [])]:
        if o not in merged:
            merged.append(o)
    return merged


def named_contexts(src, svc):
    found = []
    for c in (svc["build"].get("additional_contexts") or {}).values():
        try:
            found.append(Path(src, c).resolve().relative_to(Path(src).resolve()).as_posix())
        except ValueError:
            continue
    return found


def build_dirs(unit):
    return [unit.path, *([os.path.dirname(unit.migrations)] if unit.migrations else [])]


def changed_builders(services, src, files):
    affected = {d for u in unit_map(src).affected(files) for d in build_dirs(u)}
    owners = set()
    for n, s in services.items():
        if not s.get("build"):
            continue
        d = build_dir(src, s)
        inputs = [*([d] if d else []), *named_contexts(src, s)]
        if d in affected or any(f.startswith(i + "/") for f in files for i in inputs):
            owners.add(n)
    return owners


def is_main_service(src, services, name):
    unit = unit_map(src).by_path(build_dir(src, services[name]))
    return unit is not None and unit.name == name


def one_per_image(services, names, src):
    by_image = {}
    for n in sorted(names, key=lambda n: (not is_main_service(src, services, n), n)):
        by_image.setdefault(base_image(services[n]), n)
    return sorted(by_image.values())


def branch_changed_files(src, ref=BASE_REF):
    mb = run(["git", "merge-base", ref, "HEAD"], cwd=src, check=False, capture=True)
    if mb.returncode != 0:
        print(f"agora-env: no merge-base with {ref} in {src}; building only --slices/--services", file=sys.stderr)
        return []
    tracked = out(["git", "diff", "--name-only", mb.stdout.strip()], cwd=src).split()
    untracked = out(["git", "ls-files", "--others", "--exclude-standard"], cwd=src).split()
    return sorted(set(tracked) | set(untracked))


def resolve_builders(services, names, src):
    by_dir = {}
    for n, s in services.items():
        d = build_dir(src, s) if s.get("build") else None
        if d:
            by_dir.setdefault(d, []).append(n)
    res = set()
    for n in names:
        unit = unit_map(src).find(n) or unit_map(src).by_path(n)
        found = {n} if n in services and services[n].get("build") else set(by_dir.get(n, []))
        dirs = build_dirs(unit) if unit else []
        found.update(b for d in (dirs[1:] if found else dirs) for b in by_dir.get(d, []))
        if not found:
            sys.exit(f"agora-env: {n!r} is not a buildable compose service or repo dir")
        res |= found
    return sorted(res)


def listening_ports():
    ports = set()
    res = run(["lsof", "-nP", "-iTCP", "-sTCP:LISTEN"], check=False, capture=True)
    for line in res.stdout.splitlines()[1:]:
        m = re.search(r":(\d+) \(LISTEN\)", line)
        if m:
            ports.add(int(m.group(1)))
    return ports


def feature_port(p, slot):
    if p not in PORTS:
        sys.exit(f"agora-env: host port {p} has no place in PORTS of {Path(__file__).name}; add it there")
    return PORT_BASE + 100 * slot + PORTS.index(p)


def free_slot():
    taken = {json.loads(p.read_text()).get("slot") for p in STATE_ROOT.glob("*/state.json")}
    busy = listening_ports()
    for slot in range(SLOTS):
        if slot not in taken and not busy & {feature_port(p, slot) for p in PORTS}:
            return slot
    sys.exit(f"agora-env: no free slot, {SLOTS} envs at most; see `agora_env.py ls` and take one `down`")


def port_map(services, slot):
    pm = {}
    for s in services.values():
        for p in s.get("ports") or []:
            if p.get("published"):
                pub = int(str(p["published"]).split("-")[0])
                pm[pub] = feature_port(pub, slot)
    return pm


def rewrite_local(value, pm):
    def sub(m):
        return f"{m.group(1)}:{pm.get(int(m.group(2)), int(m.group(2)))}"
    return re.sub(r"\b(localhost|127\.0\.0\.1):(\d{2,5})\b", sub, value)


def frontend_args(name, pm):
    url = {
        "gw": f"http://localhost:{pm.get(8080, 8080)}",
        "media": f"http://localhost:{pm.get(9000, 9000)}/listing-images",
        "buyer": f"http://localhost:{pm.get(3000, 3000)}",
        "seller": f"http://localhost:{pm.get(3001, 3001)}",
    }
    return {k: url.get(v, v) for k, v in for_service(FRONTEND_ARGS, name).items()}


def make_override(env, services, owners, pm):
    built = {base_image(services[o]) for o in owners}
    out_services = {}
    for name, s in services.items():
        o = {}
        if s.get("ports"):
            o["ports"] = Tagged("!override", [
                f"127.0.0.1:{pm[int(str(p['published']).split('-')[0])]}:{p['target']}"
                for p in s["ports"] if p.get("published")
            ])
        declared = {k: str(v) for k, v in (s.get("environment") or {}).items() if v is not None}
        current = {**{k: v for k, v in for_service(CODE_DEFAULTS, name).items() if k not in (s.get("environment") or {})}, **declared}
        changed = {k: rewrite_local(v, pm) for k, v in current.items() if rewrite_local(v, pm) != v}
        changed.update({k: f"http://localhost:{pm.get(port, port)}" for k, port in for_service(FRONTEND_ORIGINS, name).items()})
        if name == "redpanda":
            changed["RPK_BROKERS"] = RPK_BROKERS
        if changed:
            o["environment"] = changed
        if name == "redpanda" and s.get("command"):
            o["command"] = [rewrite_local(c, pm).replace("external://localhost:", "external://127.0.0.1:") for c in s["command"]]
        if base_image(s) in built:
            o["image"] = f"{base_image(s)}:{env}"
            if s.get("build") and is_frontend(name):
                o["build"] = {"args": frontend_args(name, pm)}
        if o:
            out_services[name] = o
    return {"services": out_services}


def gen_stubs(src, name):
    if not name:
        return
    d = Path(src) / name
    unit = unit_map(src).by_path(name)
    if unit and unit.kind == "web":
        modules = Path(src) / "node_modules"
        if not modules.is_dir() or modules.is_symlink():
            run(["npm", "ci", "--no-audit", "--no-fund"], cwd=src)
        run(["buf", "generate"], cwd=Path(src) / unit_map().path("web-contract"), env={**os.environ, "PATH": f"{modules}/.bin:{os.environ['PATH']}"})
        return
    if unit and unit.kind == "go":
        d = Path(src) / unit_map(src).path("proto")
    gen = d / "buf.gen.yaml"
    if not gen.exists():
        return
    text = gen.read_text()
    text = text.replace("remote: buf.build/protocolbuffers/go", "local: protoc-gen-go")
    text = text.replace("remote: buf.build/grpc/go", "local: protoc-gen-go-grpc")
    text = re.sub(r"remote: buf\.build/connectrpc/go\S*", "local: protoc-gen-connect-go", text)
    with tempfile.NamedTemporaryFile("w", suffix=".yaml", delete=False) as f:
        f.write(text)
    try:
        run(["buf", "generate", "--template", f.name], cwd=d, env={**os.environ, "PATH": f"{Path.home()}/go/bin:{os.environ['PATH']}"})
    finally:
        os.unlink(f.name)


def image_id(ref):
    res = run(["docker", "image", "inspect", "-f", "{{.Id}}", ref], check=False, capture=True)
    return res.stdout.strip() if res.returncode == 0 else None


def ids_in_use():
    res = run(["docker", "ps", "-a", "--format", "{{.ID}}"], capture=True)
    ids = res.stdout.split()
    if not ids:
        return set()
    return set(run(["docker", "inspect", "-f", "{{.Image}}", *ids], check=False, capture=True).stdout.split())


def drop_unused(ids):
    used = ids_in_use()
    for i in ids:
        if i and i not in used:
            run(["docker", "rmi", i], check=False, capture=True)
            print(f"removed old image {i[7:19]}")


def build(st, services, owners):
    tag = MAIN_TAG if st["env"] == MAIN else st["env"]
    old = {}
    for o in owners:
        ref = f"{base_image(services[o])}:{tag}"
        old[o] = image_id(ref)
        gen_stubs(st["src"], build_dir(st["src"], services[o]))
        t0 = time.time()
        args = [x for k, v in frontend_args(o, {}).items() for x in ("--build-arg", f"{k}={v}")] if st["env"] == MAIN else []
        compose(st, "build", *args, o)
        print(f"built {ref} in {int(time.time() - t0)}s")
    return [i for o, i in old.items() if i and i != image_id(f"{base_image(services[o])}:{tag}")]


def check_images(services, run_set, owners, env):
    built = {base_image(services[o]) for o in owners}
    missing = []
    for n in run_set:
        img = services[n].get("image")
        if not img or base_image(services[n]) in built:
            continue
        if ":" in img and image_id(img) is None and services[n].get("build"):
            missing.append(img)
    if missing:
        sys.exit(f"agora-env: main images missing for env {env}: {', '.join(sorted(set(missing)))} (run `promote` or add them as owners)")


RECSYS_SEED_CLUSTERS = 6
RECSYS_SEED_ITEMS = 40
RECSYS_SEED_USERS = 120
RECSYS_SEED_PER_USER = 8
RECSYS_SEED_ROUND_GAP = 1.2
RECSYS_EXPORT_WAIT = 420
RECSYS_EXPORT_FILE = "/data/tracking_events.parquet"
PUBLISHED_LISTINGS = "select id from listings where status = 'published' order by created_at, id limit {n}"


def recsys_seed_listings(real, n=RECSYS_SEED_CLUSTERS * RECSYS_SEED_ITEMS):
    picked = list(real[:n])
    return picked + [str(uuid.uuid5(uuid.NAMESPACE_URL, f"agora-env/recsys-seed/{i}")) for i in range(n - len(picked))]


def recsys_seed_rounds(listings, run_id, users=RECSYS_SEED_USERS):
    clusters = [listings[i::RECSYS_SEED_CLUSTERS] for i in range(RECSYS_SEED_CLUSTERS)]
    rounds = [[] for _ in range(RECSYS_SEED_PER_USER)]
    for u in range(users):
        c = clusters[u % RECSYS_SEED_CLUSTERS]
        step = max(1, len(c) * RECSYS_SEED_CLUSTERS // users)
        shift = (u // RECSYS_SEED_CLUSTERS) * step % len(c)
        anon = f"envseed-{run_id}-{u}"
        for j, lid in enumerate((c[shift:] + c[:shift])[:RECSYS_SEED_PER_USER]):
            kinds = ["view"] + (["click"] if j < 3 else []) + (["add_to_cart"] if j == 0 else [])
            rounds[j] += [{"type": k, "listingId": lid, "sessionId": f"{anon}-s", "anonymousId": anon,
                           "path": f"/listing/{lid}"} for k in kinds]
    return rounds


def recsys_seed_beacons(listings, run_id, users=RECSYS_SEED_USERS):
    return [b for r in recsys_seed_rounds(listings, run_id, users) for b in r]


def post_track(url, beacons):
    req = urllib.request.Request(f"{url}/api/track", data=json.dumps(beacons).encode(), method="POST", headers={
        "Content-Type": "application/json", "Cookie": f"agora_consent=v=1&a=1&m=0&p=1&ts={int(time.time())}"})
    with urllib.request.urlopen(req, timeout=15) as r:
        return json.loads(r.read() or b"{}").get("accepted", 0)


def wait_http(url, timeout=120):
    end = time.time() + timeout
    while time.time() < end:
        try:
            with urllib.request.urlopen(url, timeout=5):
                return True
        except (urllib.error.URLError, OSError):
            time.sleep(2)
    return False


def seed_recsys(st):
    url = f"http://127.0.0.1:{st['ports'].get('8080', 8080)}"
    if not wait_http(f"{url}/healthz"):
        print(f"agora-env: recsys seed skipped: gateway {url} not healthy", file=sys.stderr)
        return None
    db = unit_map().unit("listing").db
    res = compose(st, "exec", "-T", "postgres", "psql", "-U", f"{db.removesuffix('_db')}_app", "-d", db, "-tAc",
                  PUBLISHED_LISTINGS.format(n=RECSYS_SEED_CLUSTERS * RECSYS_SEED_ITEMS), check=False, capture=True)
    real = [x.strip() for x in res.stdout.splitlines() if x.strip()] if res.returncode == 0 else []
    listings = recsys_seed_listings(real)
    run_id = uuid.uuid4().hex[:8]
    rounds = recsys_seed_rounds(listings, run_id)
    total = sum(len(r) for r in rounds)
    accepted = 0
    try:
        for n, beacons in enumerate(rounds):
            if n:
                time.sleep(RECSYS_SEED_ROUND_GAP)
            for i in range(0, len(beacons), 60):
                accepted += post_track(url, beacons[i:i + 60])
    except (urllib.error.URLError, OSError) as e:
        print(f"agora-env: recsys seed failed after {accepted} events: {e}", file=sys.stderr)
        return None
    pub = min(len(real), len(listings))
    print(f"recsys seed: {accepted}/{total} consented interaction events from {RECSYS_SEED_USERS} visitors on {len(listings)} listings ({pub} published, {len(listings) - pub} synthetic)")
    return run_id if accepted == total else None


def seeded_in_export(st, services, run_id):
    img = unit_image(st, services, "featurestore")
    q = (f"import duckdb; print(duckdb.execute(\"select count(distinct anonymous_id) from read_parquet('{RECSYS_EXPORT_FILE}') "
         f"where anonymous_id like 'envseed-{run_id}-%'\").fetchone()[0])")
    res = run(["docker", "run", "--rm", "-v", f"{st['project']}_analytics_data:/data:ro", "--entrypoint", "python", img, "-c", q],
              check=False, capture=True)
    if res.returncode != 0:
        return None
    try:
        return int(res.stdout.strip().splitlines()[-1])
    except (ValueError, IndexError):
        return None


def wait_recsys_export(st, services, run_id, timeout=RECSYS_EXPORT_WAIT, poll=5):
    end = time.time() + timeout
    print(f"waiting up to {timeout}s for the analytics Parquet export to hold the recsys seed ...")
    while True:
        n = seeded_in_export(st, services, run_id)
        if n is not None and n >= RECSYS_SEED_USERS:
            print(f"recsys seed exported: {n} visitors in {RECSYS_EXPORT_FILE}")
            return True
        if time.time() >= end:
            print(f"agora-env: recsys seed not in the analytics export after {timeout}s (seen {n}); "
                  f"retry later with `agora_env.py wait-seed {st['env']}`", file=sys.stderr)
            return False
        time.sleep(poll)


def write_dc_wrapper(st):
    d = state_dir(st["env"])
    d.mkdir(parents=True, exist_ok=True)
    files = " ".join(f"'{a}'" for a in compose_files(st))
    w = d / "dc.sh"
    exports = "".join(f"export {k}='{v}'\n" for k, v in host_env(st).items())
    w.write_text(f"#!/bin/sh\n{exports}cd '{st['src']}' || exit 1\nexec docker compose -p '{st['project']}' {files} \"$@\"\n")
    w.chmod(0o755)
    return w


def is_job(svc):
    return bool(JOB_PROFILES & set(svc.get("profiles") or []))


def wanted_builders(services, src, files, changed, start, with_optional):
    run_set = closure(services, start | {n for n in changed if not services[n].get("profiles")}, with_optional)
    own = lambda n: any(f.startswith(f"{build_dir(src, services[n])}/") for f in files)
    return {n for n in changed if not services[n].get("profiles") or own(n) or run_set & set(image_users(services, n))}


def cmd_plan(a, overlays=None):
    src = Path(a.src or REPO).resolve()
    unit_map(src)
    services = config(src, overlays or default_overlays())
    names = list(a.services or [])
    if a.slices:
        names += owners_from_slices(a.slices)
    files = branch_changed_files(src)
    changed = changed_builders(services, src, files)
    if not names and not changed:
        sys.exit(f"agora-env: give --slices or --services (no service differs from {BASE_REF})")
    named = set(resolve_builders(services, names, src))
    start = {runtime("gateway")} | named | set(a.with_ or [])
    if a.slices:
        start |= slice_extras(a.slices, src)
    changed = wanted_builders(services, src, files, changed, start, a.with_optional)
    builders = named | changed
    for o in builders:
        start.update(image_users(services, o))
    run_set = sorted(closure(services, start, a.with_optional))
    web = {n for n in run_set if is_frontend(n) and services[n].get("build")}
    return src, services, one_per_image(services, builders | web, src), run_set


def cmd_plan_print(a):
    _, _, owners, run_set = cmd_plan(a)
    print("build:", " ".join(owners))
    print("run:  ", " ".join(run_set))


def cmd_up(a):
    env = slug(a.env)
    if env in (MAIN, MAIN_PROJECT):
        sys.exit(f"agora-env: {env} names the main env, which is updated with `promote`")
    with env_lock(env, "up"):
        up(a, env)


def refuse_takeover(env, prev, src, force):
    owner = Path(prev["src"]) if prev.get("src") else None
    if owner and owner != src and owner.is_dir() and not force:
        sys.exit(f"agora-env: env {env} belongs to {owner}; choose another name, or pass --force to take it over")


def up(a, env):
    prev = json.loads((state_dir(env) / "state.json").read_text()) if (state_dir(env) / "state.json").exists() else {}
    refuse_takeover(env, prev, Path(a.src or REPO).resolve(), a.force)
    unit_map(a.src or REPO)
    overlays = merge_overlays(prev.get("overlays"), a.overlay)
    src, services, owners, run_set = cmd_plan(a, overlays)
    branch = out(["git", "rev-parse", "--abbrev-ref", "HEAD"], cwd=src).strip()
    with file_lock("slots", fcntl.LOCK_EX):
        slot = free_slot() if prev.get("slot") is None else prev["slot"]
        pm = port_map(services, slot)
        st = {"env": env, "project": env, "src": str(src), "branch": a.branch or branch, "slot": slot, "ready": False,
              "owners": sorted(set(prev.get("owners", [])) | set(owners)), "services": sorted(set(prev.get("services", [])) | set(run_set)),
              "overlays": overlays, "ports": {str(k): v for k, v in pm.items()}}
        if prev.get("recsys_seeded"):
            st["recsys_seeded"] = prev["recsys_seeded"]
        save_state(st)
    (state_dir(env) / "override.yaml").write_text(yaml.dump(make_override(env, services, st["owners"], pm), sort_keys=False))
    write_dc_wrapper(st)
    check_images(services, st["services"], st["owners"], env)
    old = [] if a.no_build else build(st, services, owners)
    compose_up(st, [n for n in st["services"] if not is_job(services.get(n, {}))])
    if runtime("gateway") in st["services"]:
        compose(st, "restart", runtime("gateway"), capture=True)
    if {runtime("recsys"), runtime("analytics")} <= set(st["services"]) and not st.get("recsys_seeded"):
        run_id = seed_recsys(st)
        if run_id:
            st["recsys_seeded"] = run_id
            save_state(st)
            if a.seed_wait:
                wait_recsys_export(st, services, run_id, a.seed_wait)
    drop_unused(old)
    st["ready"] = True
    save_state(st)
    print(f"env {env} up: project {env}, gateway http://localhost:{pm.get(8080)}, frontend http://localhost:{pm.get(3000)}")


def cmd_wait_seed(a):
    with env_lock(slug(a.env), "wait-seed", shared=True):
        wait_seed(a)


def wait_seed(a):
    st = load_state(slug(a.env))
    run_id = st.get("recsys_seeded")
    if not isinstance(run_id, str):
        sys.exit(f"agora-env: env {st['env']} has no recorded recsys seed run (up seeds it when the recsys unit is in the env)")
    unit_map(st["src"])
    services = config(st["src"], st.get("overlays", []))
    sys.exit(0 if wait_recsys_export(st, services, run_id, a.timeout) else 1)


def container(st, name):
    return f"{st['project']}-{name}-1"


def image_ref(st, services, name):
    s = services.get(name) or {}
    built = {base_image(services[o]) for o in st.get("owners", []) if o in services}
    tag = st["env"] if st["env"] != MAIN and base_image(s) in built else MAIN_TAG
    return f"{base_image(s)}:{tag}"


def unit_image(st, services, uid):
    unit = unit_map().unit(uid)
    return image_ref(st, services, unit.name) if unit.name in services else f"{unit.images[0]}:{MAIN_TAG}"


def unit_services(services):
    names = [u.name for u in unit_map().of_kind(*units.SERVICE_KINDS)]
    return [n for n in services if not n.endswith("-migrate") and any(n == u or n.startswith(f"{u}-") for u in names)]


def e2e_exports(st):
    unit_map(st["src"])
    services = config(st["src"], st.get("overlays", []))
    pm = {int(k): v for k, v in st.get("ports", {}).items()}
    port = lambda p: pm.get(p, p)
    P = st["project"]
    e = {
        "AGORA_ENV": st["env"], "HEADLESS": "true", "BASE_URL": f"http://localhost:{port(3000)}", "GATEWAY_URL": f"http://localhost:{port(8080)}",
        "KAFKA_BROKERS": f"127.0.0.1:{port(19092)}",
        "SELLER_BASE_URL": f"http://localhost:{port(3001)}", "ADMIN_BASE_URL": f"http://localhost:{port(3002)}", "FLIPT_URL": f"http://localhost:{port(8083)}",
        "AI_URL": f"http://localhost:{port(8001)}", "PROMETHEUS_URL": f"http://localhost:{port(9090)}",
        "MLFLOW_URL": f"http://localhost:{port(5050)}", "MINIO_URL": f"http://localhost:{port(9000)}",
        "SRM_OPENSEARCH_URL": f"http://localhost:{port(9200)}", "QDRANT_URL": f"http://localhost:{port(6333)}",
        "STACK_NETWORK": f"{P}_default", "MODELREGISTRY_COMPOSE_PROJECT": P, "UIF_COMPOSE_PROJECT": P,
        "DC_WRAPPER": str(write_dc_wrapper(st)), "WAREHOUSE_DB_PATH": "/data/analytics.duckdb",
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
    e.update(host_env(st))
    c = lambda n: container(st, n)
    for k in ("POSTGRES", "PLP_POSTGRES", "OIC_INV_POSTGRES", "AUDIT_POSTGRES", "KYC_POSTGRES", "BCO_POSTGRES", "BDL_POSTGRES"):
        e[f"{k}_CONTAINER"] = c("postgres")
    for k in ("REDPANDA", "PLP_REDPANDA"):
        e[f"{k}_CONTAINER"] = c("redpanda")
    e.update({"REDIS_CONTAINER": c("redis"), "JAEGER_CONTAINER": c("jaeger"), "MS_ROUTER_CONTAINER": c("modelserve"),
              "MLFLOW_CONTAINER": c("mlflow"), "GA4_RELAY_CONTAINER": c("ga4-relay"),
              "FLIPT_CONTAINER": c("flipt"), "KYC_MINIO_CONTAINER": c("minio"),
              "GRAFANA_CONTAINER": c("grafana"), "SEARCH_INDEXER_CONTAINER": c("search-indexer")})
    e.update({f"{knob}_CONTAINER": c(runtime(uid)) for knob, uid in E2E_CONTAINERS.items()})
    e.update({f"{knob}_IMAGE": unit_image(st, services, uid) for knob, uid in E2E_IMAGES.items()})
    for n in unit_services(services):
        k = n.upper().replace("-", "_")
        for pre in ("PLP", "OIC_INV"):
            e[f"{pre}_{k}_CONTAINER"] = c(n)
            e[f"{pre}_{k}_IMAGE"] = image_ref(st, services, n)
        e[f"UIF_{k}_CONTAINER"] = c(n)
    return e


def cmd_e2e_env(a):
    st = load_state(slug(a.env) if a.env != MAIN else MAIN)
    for k, v in e2e_exports(st).items():
        print(f"export {k}='{v}'")


def login_seconds(url):
    body = json.dumps({"identifier": f"ready-{uuid.uuid4().hex}", "password": "not-a-real-password"}).encode()
    req = urllib.request.Request(f"{url}/{LOGIN_RPC}", data=body, method="POST", headers={"Content-Type": "application/json"})
    t0 = time.monotonic()
    try:
        with urllib.request.urlopen(req, timeout=10):
            pass
    except urllib.error.HTTPError as e:
        if e.code != 401:
            return None
    except (urllib.error.URLError, OSError):
        return None
    return time.monotonic() - t0


def wait_ready(st, timeout=180):
    if runtime("identity") not in st.get("services", [runtime("identity")]):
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
    moved = {p: host for p, host in (st.get("ports") or {}).items() if host != feature_port(int(p), st["slot"])} if st.get("slot") is not None else {}
    if moved:
        sys.exit(f"agora-env: env {st['env']} was started with another port table; run `down` and `up` again")


def cmd_e2e(a):
    args = list(a.pytest)
    if args and args[0] == "--":
        args = args[1:]
    if not args and not a.all:
        sys.exit("agora-env: give test paths, or --all for the full suite")
    env = slug(a.env) if a.env != MAIN else MAIN
    with env_lock(env, "e2e", shared=not a.with_overlays):
        st = load_state(env)
        check_testable(st)
        wt = Path(a.wt or st["src"]).resolve()
        args = e2e_paths(args)
        wait_ready(st)
        code = e2e_with_overlays(st, wt, args) if a.with_overlays else run_pytest(st, wt, args)
    sys.exit(code)


def run_pytest(st, wt, args, quiet=False, extra=None):
    py = e2e_python(wt)
    env = {**os.environ, **e2e_exports(st), **(extra or {})}
    e2e = wt / unit_map(wt).path("e2e")
    out_to = subprocess.DEVNULL if quiet else None
    return subprocess.run([str(py), "-m", "pytest", "-q", "-p", "no:cacheprovider", *args], cwd=e2e, env=env, stdout=out_to).returncode


def overlay_marks(src):
    root = Path(src) / unit_map(src).path("e2e") / "compose"
    names = sorted(p.name for p in root.glob(f"*{OVERLAY_SUFFIX}"))
    return {"overlay_" + n.removesuffix(OVERLAY_SUFFIX).replace("-", "_"): p for n, p in zip(names, overlay_paths(names))}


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
        resolved = config(st["src"], st["overlays"])
        pm = port_map(resolved, st["slot"])
        st["ports"] = {str(k): v for k, v in pm.items()}
        override = make_override(st["env"], resolved, st["owners"], pm)
        (state_dir(st["env"]) / "override.yaml").write_text(yaml.dump(override, sort_keys=False))
    write_dc_wrapper(st)
    compose(st, "up", "-d", "--no-build", "--no-deps", "--wait", *services)
    compose(st, "restart", runtime("gateway"), capture=True)
    wait_http(f"http://localhost:{st.get('ports', {}).get('8080', 8080)}/healthz")


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


@contextlib.contextmanager
def next_dev(st, wt):
    app = unit_map(wt).path("buyer")
    gen_stubs(wt, app)
    url, gateway = f"http://localhost:{free_port()}", f"http://localhost:{st.get('ports', {}).get('8080', 8080)}"
    env = {**os.environ, "GATEWAY_URL": gateway, "NEXT_PUBLIC_GATEWAY_URL": gateway}
    log = state_dir(st["env"]) / "next-dev.log"
    log.parent.mkdir(parents=True, exist_ok=True)
    with log.open("w") as f:
        server = subprocess.Popen(["npm", "run", "dev", "--", "-p", url.rsplit(":", 1)[1]], cwd=wt / app, env=env, stdout=f, stderr=f, start_new_session=True)
    try:
        if not wait_http(f"{url}/dev/ui", NEXT_DEV_WAIT):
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
    before = running_services(st)
    for mark, (profile, services) in PROFILE_MARKS.items():
        if selects(mark) and not set(services) <= before:
            compose(st, "--profile", profile, "up", "-d", "--wait", *services)
    try:
        codes = [run_pytest(st, wt, [*paths, "-m", both(expr, f"not ({' or '.join([*files, NEXT_DEV_MARK])})")])]
        codes += run_overlay_stages(st, wt, paths, expr, {m: f for m, f in files.items() if selects(m)})
        if selects(NEXT_DEV_MARK):
            with next_dev(st, wt) as url:
                codes.append(run_pytest(st, wt, [*paths, "-m", both(expr, NEXT_DEV_MARK)], extra={"BASE_URL": url}))
    finally:
        started = sorted(running_services(st) - before)
        if started:
            compose(st, "--profile", "*", "stop", *started)
    ran = [c for c in codes if c != NO_TESTS]
    return max(ran) if ran else NO_TESTS


def running_services(st):
    return set(compose(st, "ps", "--services", capture=True).stdout.split())


def run_overlay_stages(st, wt, paths, expr, files):
    running, codes = running_services(st), []
    needed = {m: set(yaml.safe_load((Path(st["src"]) / f).read_text())["services"]) & running for m, f in files.items()}
    for stage in overlay_stages(needed):
        services = sorted(set().union(*stage.values()))
        layered = {**st, "overlays": merge_overlays(st.get("overlays"), [files[m] for m in stage])}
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
    main_tree = Path(out(["git", "rev-parse", "--path-format=absolute", "--git-common-dir"], cwd=REPO).strip()).parent
    cands = [Path(os.environ["AGORA_E2E_PYTHON"])] if os.environ.get("AGORA_E2E_PYTHON") else []
    cands += [r / unit_map(wt).path("e2e") / ".venv" / "bin" / "python" for r in (wt, REPO, main_tree)]
    py = next((c for c in cands if c.exists()), None)
    if not py:
        sys.exit("agora-env: no venv found in the e2e unit (set AGORA_E2E_PYTHON)")
    return py


def e2e_paths(args):
    return [x.removeprefix(f"{unit_map().path('e2e')}/") for x in args]


def cmd_dc(a):
    st = load_state(slug(a.env) if a.env != MAIN else MAIN)
    args = a.args[1:] if a.args and a.args[0] == "--" else a.args
    sys.exit(compose(st, *args, check=False).returncode)


def env_images(env):
    names = image_re()
    res = out(["docker", "images", "--format", "{{.Repository}}:{{.Tag}}"])
    return sorted(r for r in res.split() if r.endswith(f":{env}") and names.match(r.rsplit(":", 1)[0]))


def cmd_down(a):
    env = slug(a.env)
    if env in (MAIN, MAIN_PROJECT):
        sys.exit("agora-env: refusing to remove main")
    if not state_dir(env).is_dir() and not a.force:
        sys.exit(f"agora-env: no env {env!r}; to remove the compose project {env!r} with its volumes anyway, pass --force")
    with env_lock(env, "down"):
        down(env)


def down(env):
    p = state_dir(env) / "state.json"
    if p.exists() and Path(load_state(env)["src"]).is_dir():
        compose(load_state(env), "down", "-v", "--remove-orphans", check=False)
    else:
        run(["docker", "compose", "-p", env, "down", "-v", "--remove-orphans"], check=False)
    label = f"label=com.docker.compose.project={env}"
    left = out(["docker", "ps", "-aq", "--filter", label]).split()
    if left:
        run(["docker", "rm", "-f", *left], check=False, capture=True)
    vols = out(["docker", "volume", "ls", "-q", "--filter", label]).split()
    if vols and run(["docker", "volume", "rm", *vols], check=False, capture=True).returncode != 0:
        print(f"agora-env: some volumes of {env} are still in use: {' '.join(vols)}", file=sys.stderr)
    imgs = env_images(env)
    if imgs:
        run(["docker", "rmi", *imgs], check=False)
    shutil.rmtree(state_dir(env), ignore_errors=True)
    print(f"env {env} removed ({len(imgs)} images)")


def export_main(sha):
    src = STATE_ROOT / "main-src"
    if src.exists():
        shutil.rmtree(src)
    src.mkdir(parents=True)
    with tempfile.NamedTemporaryFile(suffix=".tar", delete=False) as f:
        run(["git", "archive", "--format=tar", "-o", f.name, sha], cwd=REPO)
    with tarfile.open(f.name) as t:
        t.extractall(src, filter="tar")
    os.unlink(f.name)
    return src


def changed_files(old, new):
    return out(["git", "diff", "--name-only", f"{old}..{new}"], cwd=REPO).split()


def deployed_owners(services, owners, existing, has_image, src=None):
    by_image = {}
    key = (lambda n: (not is_main_service(src, services, n), n)) if src else (lambda n: n)
    for o in sorted(owners, key=key):
        img = base_image(services[o])
        if set(image_users(services, o)) & existing or has_image(img):
            by_image.setdefault(img, o)
    return sorted(by_image.values())


def cmd_promote(a):
    with env_lock(MAIN, "promote"):
        promote(a)


def promote(a):
    run(["git", "fetch", "-q", "origin"], cwd=REPO)
    new = out(["git", "rev-parse", a.ref], cwd=REPO).strip()
    p = state_dir(MAIN) / "state.json"
    prev = json.loads(p.read_text()) if p.exists() else {}
    old = a.since or prev.get("deployed")
    if not old:
        sys.exit("agora-env: first promote needs --since <sha the running main was built from>")
    src = export_main(new)
    unit_map(src)
    st = {"env": MAIN, "project": MAIN_PROJECT, "src": str(src), "branch": "main", "slot": None,
          "overlays": prev.get("overlays", default_overlays()) if not a.overlay else default_overlays() + a.overlay, "ports": {}, "owners": []}
    services = config(src, st["overlays"])
    files = changed_files(old, new)
    owners = changed_builders(services, src, files)
    owners.update(resolve_builders(services, a.services or [], src))
    existing = set(out(["docker", "ps", "-a", "--filter", f"label=com.docker.compose.project={MAIN_PROJECT}", "--format", '{{.Label "com.docker.compose.service"}}']).split())
    running = set(out(["docker", "ps", "--filter", f"label=com.docker.compose.project={MAIN_PROJECT}", "--format", '{{.Label "com.docker.compose.service"}}']).split())
    owners = deployed_owners(services, owners, existing, lambda img: image_id(f"{img}:{MAIN_TAG}") is not None, src)
    compose_changed = any(f.endswith((".yaml", ".yml")) and (f == "compose.yaml" or f.startswith((f"{unit_map().path('compose')}/", f"{unit_map().path('e2e')}/compose/"))) for f in files)
    print(f"promote {old[:8]}..{new[:8]}: build {' '.join(owners) or '-'}{'; compose changed' if compose_changed else ''}")
    if a.dry_run:
        return
    down = [x for x in MAIN_INFRA if x in services and x not in running]
    if down:
        sys.exit(f"agora-env: main infra not running: {' '.join(down)}; start it first: {state_dir(MAIN) / 'dc.sh'} up -d {' '.join(down)}")
    write_dc_wrapper(st)
    olds = build(st, services, owners) if owners else []
    touched = sorted({u for o in owners for u in image_users(services, o)} & existing)
    failed = [t for t in touched if t.endswith("-migrate") and compose(st, "up", "--no-build", "--no-deps", "--force-recreate", t, check=False).returncode != 0]
    if failed:
        sys.exit(f"agora-env: migrate failed: {' '.join(failed)}; main stays at {old[:8]} (check `{state_dir(MAIN) / 'dc.sh'} logs {failed[0]}`)")
    up = [x for x in touched if not x.endswith("-migrate") and x in running]
    stopped = [x for x in touched if not x.endswith("-migrate") and x not in running]
    if up:
        compose(st, "up", "-d", "--no-build", "--no-deps", "--force-recreate", *up)
    if stopped:
        compose(st, "up", "--no-start", "--no-build", "--no-deps", "--force-recreate", *stopped)
    if compose_changed:
        rest = sorted(running - set(up) - {"redpanda-init"})
        if rest:
            compose(st, "up", "-d", "--no-build", "--no-deps", *rest)
    if (up or compose_changed) and runtime("gateway") in running and runtime("gateway") not in up:
        run(["docker", "restart", container(st, runtime("gateway"))], capture=True)
    drop_unused(olds)
    st["deployed"] = new
    save_state(st)
    print(f"main at {new[:8]}; recreated {' '.join(up) or '-'}; refreshed stopped {' '.join(stopped) or '-'}")


def cmd_gc(a):
    live = {p.parent.name for p in STATE_ROOT.glob("*/state.json")}
    used = ids_in_use()
    names = image_re()
    removed = []
    for line in out(["docker", "images", "--format", "{{.Repository}}:{{.Tag}} {{.ID}}"]).splitlines():
        ref, iid = line.split()
        repo, tag = ref.rsplit(":", 1)
        if not names.match(repo) or tag == MAIN_TAG or tag in live or tag == "<none>":
            continue
        full = image_id(ref)
        if full in used:
            continue
        if a.apply:
            run(["docker", "rmi", ref], check=False, capture=True)
        removed.append(ref)
    print(("removed" if a.apply else "would remove") + f" images: {' '.join(removed) or '-'}")
    if a.apply:
        run(["docker", "builder", "prune", "-f", "--filter", f"until={a.keep}"])
    else:
        print(f"would prune build cache older than {a.keep}")
    branches = set(out(["git", "for-each-ref", "--format=%(refname:short)", "refs/heads"], cwd=REPO).split())
    for env in sorted(live - {MAIN}):
        b = load_state(env).get("branch")
        if b and b not in branches:
            print(f"env {env}: branch {b} is gone -> agora_env.py down {env}")


def cmd_ls(a):
    for p in sorted(STATE_ROOT.glob("*/state.json")):
        st = json.loads(p.read_text())
        if a.porcelain:
            if st["env"] != MAIN:
                print(f"{st['env']} {st.get('branch') or '-'}")
            continue
        pm = st.get("ports") or {}
        print(f"{st['env']:<24} project={st['project']:<20} branch={st.get('branch')} gateway=:{pm.get('8080', 8080)} owners={','.join(st.get('owners', [])) or '-'}")


REGISTRY = "localhost:5001"
INFRA_FILES = {
    "postgres": "postgres/postgres.yaml", "redpanda": "infra/redpanda.yaml", "redis": "infra/valkey.yaml",
    "flipt": "infra/flipt.yaml", "opensearch": "infra/opensearch.yaml", "qdrant": "infra/qdrant.yaml", "minio": "infra/minio.yaml",
}
K8S_HOST = {"redis": "valkey"}


def preview_hosts(env):
    return f"e2e-{env}.localtest.me", f"api.e2e-{env}.localtest.me"


def kube(*args, check=True, capture=True):
    return run(["kubectl", "--context", "kind-marketplace", *args], check=check, capture=capture)


def ensure_cluster():
    cluster = REPO / unit_map().path("cluster")
    if "marketplace" not in out(["kind", "get", "clusters"]).split():
        print(f"kind cluster missing: running make -C {cluster} preview-cluster-up (several minutes)")
        run(["make", "-C", str(cluster), "preview-cluster-up"])
    else:
        gitea.up()
        gitea.publish(REPO)
        kube("apply", "-f", str(cluster / "argocd" / "preview-root-app.yaml"))


def k8s_value(v, fe, api):
    v = str(v)
    for h, k in K8S_HOST.items():
        v = re.sub(rf"(?<![\w.-]){h}(?=:\d)", k, v)
    v = re.sub(r"([a-z0-9-]+)\.marketplace\.svc", r"\1", v)
    return v.replace("http://localhost:3000", f"http://{fe}").replace("http://localhost:8080", f"http://{api}")


def push_image(ref, repo):
    iid = image_id(ref)
    if not iid:
        sys.exit(f"agora-env: image {ref} not found")
    tag = f"sha-{iid.split(':')[-1][:12]}"
    target = f"{REGISTRY}/{repo}:{tag}"
    run(["docker", "tag", ref, target])
    run(["docker", "push", "-q", target], capture=True)
    run(["docker", "rmi", target], check=False, capture=True)
    return tag


def preview_frontend(src, env, fe, api):
    buyer = unit_map(src).unit("buyer")
    gen_stubs(src, buyer.path)
    ref = f"{buyer.images[0]}:{env}-preview"
    old = image_id(ref)
    args = {"NEXT_PUBLIC_GTM_ID": "GTM-E2E0001", "NEXT_PUBLIC_GATEWAY_URL": f"http://{api}",
            "NEXT_PUBLIC_MEDIA_BASE_URL": f"http://{api}/listing-images", "NEXT_PUBLIC_SELLER_APP_URL": ""}
    cmd = ["docker", "build", "-q", "-t", ref, "-f", str(Path(src) / buyer.path / "Dockerfile")]
    for k, v in args.items():
        cmd += ["--build-arg", f"{k}={v}"]
    run(cmd + [str(src)], capture=True)
    if old and old != image_id(ref):
        drop_unused([old])
    return ref


def gitea_write(env, files):
    def change(tree):
        d = tree / "envs" / "e2e" / "initiatives" / env
        if d.exists():
            shutil.rmtree(d)
        if files:
            d.mkdir(parents=True)
            for name, doc in files.items():
                (d / name).write_text(yaml.dump(doc, sort_keys=False, width=1000))

    if not gitea.write(f"e2e: {'up' if files else 'down'} {env}", change):
        return
    for appset in ("e2e-infra", "e2e-services"):
        kube("-n", "argocd", "annotate", "applicationset", appset, "argocd.argoproj.io/application-set-refresh=true", "--overwrite", check=False)


def preview_apps(env):
    res = kube("-n", "argocd", "get", "applications", "-l", f"agora/preview={env}", "-o", "json", check=False)
    return json.loads(res.stdout or '{"items": []}')["items"] if res.returncode == 0 else []


def wait_apps(env, want, timeout):
    t0 = time.time()
    while time.time() - t0 < timeout:
        apps = preview_apps(env)
        if want == 0 and not apps:
            return True
        if want and len(apps) >= want:
            bad = [a["metadata"]["name"] for a in apps
                   if a.get("status", {}).get("health", {}).get("status") != "Healthy"
                   or a.get("status", {}).get("sync", {}).get("status") != "Synced"]
            if not bad:
                return True
        time.sleep(10)
    return False


def preview_secrets(env, services):
    script = REPO / unit_map().path("cluster") / "db-secrets.sh"
    run(["bash", str(script), f"e2e-{env}", *(n for n in services if unit_map().by_name(n).db)])


def cmd_preview_up(a):
    env = slug(a.env)
    src, services, owners, run_set = cmd_plan(a, preview_overlays())
    gitops = REPO / unit_map().path("gitops")
    buyer, gateway = runtime("buyer"), runtime("gateway")
    chart = {p.stem for p in (gitops / "services").glob("*.yaml")}
    svcs = sorted((set(run_set) & chart) | ({buyer} if a.ui else set()))
    skipped = sorted(n for n in unit_services(run_set) if n not in chart)
    infra = sorted({INFRA_FILES[n] for n in run_set if n in INFRA_FILES} | {INFRA_FILES["postgres"], INFRA_FILES["redpanda"]})
    fe, api = preview_hosts(env)
    ensure_cluster()
    preview_secrets(env, svcs)
    built = {base_image(services[o]) for o in owners}
    migrate_tags = {}

    def local_ref(name):
        image = base_image(services[name])
        ref = f"{image}:{env}"
        return ref if image in built and image_id(ref) else f"{image}:{MAIN_TAG}"

    files = {"env.yaml": {"id": env, "infraInclude": "{" + ",".join(infra) + "}", "services": [{"name": n} for n in svcs]}}
    for n in svcs:
        if n == buyer:
            ref = preview_frontend(src, env, fe, api)
        else:
            ref = local_ref(n)
        repo = f"agora-{n}"
        tag = push_image(ref, repo)
        envmap = {k: k8s_value(v, fe, api)
                  for k, v in (services[n].get("environment") or {}).items() if v is not None and k != "DATABASE_URL"}
        base = yaml.safe_load((gitops / "services" / f"{n}.yaml").read_text()) or {}
        for k, v in (base.get("env") or {}).items():
            if k not in envmap and isinstance(v, str) and ".marketplace.svc" in v:
                envmap[k] = k8s_value(v, fe, api)
        migrates = unit_map().by_name(n).migrations is not None
        doc = {"images": {repo: tag}, "env": envmap, "secrets": {"enabled": migrates}}
        if migrates:
            migrate_repo = base_image(services[f"{n}-migrate"])
            if migrate_repo not in migrate_tags:
                migrate_tags[migrate_repo] = push_image(local_ref(f"{n}-migrate"), migrate_repo)
            doc["migrate"] = {"tag": migrate_tags[migrate_repo]}
        if n == gateway:
            doc["ingress"] = {"enabled": True, "host": api, "path": "/"}
        if n == buyer:
            doc["ingress"] = {"enabled": True, "host": fe, "path": "/", "annotations": None}
        files[f"{n}.yaml"] = doc
        print(f"{n}: {ref} -> {REGISTRY}/{repo}:{tag}")
    gitea_write(env, files)
    st_path = state_dir(f"preview-{env}")
    st_path.mkdir(parents=True, exist_ok=True)
    (st_path / "preview.json").write_text(json.dumps({"env": env, "services": svcs, "infra": infra}, indent=2) + "\n")
    if skipped:
        print(f"not deployable by the chart (left out): {' '.join(skipped)}")
    print(f"waiting for {len(svcs) + 1} apps in namespace e2e-{env} ...")
    if not wait_apps(env, len(svcs) + 1, a.timeout):
        sys.exit(f"agora-env: preview e2e-{env} not Healthy after {a.timeout}s (kubectl -n argocd get applications -l agora/preview={env})")
    print(f"preview e2e-{env} Healthy: frontend http://{fe} gateway http://{api}")


def cmd_preview_e2e(a):
    env = slug(a.env)
    fe, api = preview_hosts(env)
    args = list(a.pytest)
    if args and args[0] == "--":
        args = args[1:]
    if not args:
        args = ["-m", "smoke"]
    wt = Path(a.wt or REPO).resolve()
    py = e2e_python(wt)
    e = {**os.environ, "AGORA_ENV": f"preview-{env}", "HEADLESS": "true", "BASE_URL": f"http://{fe}", "GATEWAY_URL": f"http://{api}"}
    sys.exit(subprocess.run([str(py), "-m", "pytest", "-q", "-p", "no:cacheprovider", *args], cwd=wt / unit_map(wt).path("e2e"), env=e).returncode)


def cmd_preview_down(a):
    env = slug(a.env)
    if "marketplace" in out(["kind", "get", "clusters"]).split():
        gitea_write(env, {})
        if not wait_apps(env, 0, a.timeout):
            print(f"apps of e2e-{env} still present after {a.timeout}s")
        kube("delete", "namespace", f"e2e-{env}", "--ignore-not-found", "--wait=false", check=False)
    shutil.rmtree(state_dir(f"preview-{env}"), ignore_errors=True)
    imgs = [r for r in out(["docker", "images", "--format", "{{.Repository}}:{{.Tag}}"]).split() if r.endswith(f":{env}-preview")]
    if imgs:
        run(["docker", "rmi", *imgs], check=False, capture=True)
    print(f"preview e2e-{env} removed")


def cmd_preview_status(a):
    for app in preview_apps(slug(a.env)):
        st = app.get("status", {})
        print(f"{app['metadata']['name']:<40} {st.get('sync', {}).get('status', '?'):<10} {st.get('health', {}).get('status', '?')}")


def parser():
    ap = argparse.ArgumentParser(prog="agora_env.py")
    sub = ap.add_subparsers(dest="cmd", required=True)

    def scope(p):
        p.add_argument("--slices")
        p.add_argument("--services", type=lambda s: [x for x in s.split(",") if x])
        p.add_argument("--with", dest="with_", action="extend", type=lambda s: [x for x in s.split(",") if x])
        p.add_argument("--with-optional", action="store_true")
        p.add_argument("--src")

    p = sub.add_parser("plan")
    scope(p)
    p.set_defaults(fn=cmd_plan_print)
    p = sub.add_parser("up")
    p.add_argument("env")
    scope(p)
    p.add_argument("--branch")
    p.add_argument("--overlay", action="append")
    p.add_argument("--no-build", action="store_true")
    p.add_argument("--seed-wait", type=int, default=RECSYS_EXPORT_WAIT)
    p.add_argument("--force", action="store_true")
    p.set_defaults(fn=cmd_up)
    p = sub.add_parser("wait-seed")
    p.add_argument("env")
    p.add_argument("--timeout", type=int, default=RECSYS_EXPORT_WAIT)
    p.set_defaults(fn=cmd_wait_seed)
    p = sub.add_parser("e2e-env")
    p.add_argument("env")
    p.set_defaults(fn=cmd_e2e_env)
    p = sub.add_parser("e2e")
    p.add_argument("env")
    p.add_argument("--wt")
    p.add_argument("--all", action="store_true")
    p.add_argument("--with-overlays", action="store_true")
    p.add_argument("pytest", nargs=argparse.REMAINDER)
    p.set_defaults(fn=cmd_e2e)
    p = sub.add_parser("dc")
    p.add_argument("env")
    p.add_argument("args", nargs=argparse.REMAINDER)
    p.set_defaults(fn=cmd_dc)
    p = sub.add_parser("down")
    p.add_argument("env")
    p.add_argument("--force", action="store_true")
    p.set_defaults(fn=cmd_down)
    p = sub.add_parser("promote")
    p.add_argument("--ref", default="origin/main")
    p.add_argument("--since")
    p.add_argument("--overlay", action="append")
    p.add_argument("--services", type=lambda s: [x for x in s.split(",") if x])
    p.add_argument("--dry-run", action="store_true")
    p.set_defaults(fn=cmd_promote)
    p = sub.add_parser("gc")
    p.add_argument("--apply", action="store_true")
    p.add_argument("--keep", default="72h")
    p.set_defaults(fn=cmd_gc)
    p = sub.add_parser("preview")
    psub = p.add_subparsers(dest="pcmd", required=True)
    q = psub.add_parser("up")
    q.add_argument("env")
    scope(q)
    q.add_argument("--ui", action="store_true")
    q.add_argument("--timeout", type=int, default=900)
    q.set_defaults(fn=cmd_preview_up)
    q = psub.add_parser("e2e")
    q.add_argument("env")
    q.add_argument("--wt")
    q.add_argument("pytest", nargs=argparse.REMAINDER)
    q.set_defaults(fn=cmd_preview_e2e)
    q = psub.add_parser("down")
    q.add_argument("env")
    q.add_argument("--timeout", type=int, default=300)
    q.set_defaults(fn=cmd_preview_down)
    q = psub.add_parser("status")
    q.add_argument("env")
    q.set_defaults(fn=cmd_preview_status)
    p = sub.add_parser("ls")
    p.add_argument("--porcelain", action="store_true")
    p.set_defaults(fn=cmd_ls)
    return ap


def main():
    a = parser().parse_args()
    a.fn(a)


if __name__ == "__main__":
    main()
