import json
import os
import re
import sys
import time
from pathlib import Path

import yaml

from envlib import core, ports, state

OVERLAYS = ["standing.yaml"]
PREVIEW_OVERLAYS = ["preview.yaml"]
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
JOB_PROFILES = {"jobs", "featurestore", "forecast"}


def overlay_paths(names):
    return [f"{core.unit_map().path('e2e')}/compose/{o}" for o in names]


def default_overlays():
    return overlay_paths(OVERLAYS)


def preview_overlays():
    return overlay_paths(PREVIEW_OVERLAYS)


class Tagged:
    def __init__(self, tag, value):
        self.tag = tag
        self.value = value


yaml.add_representer(Tagged, lambda d, x: d.represent_sequence(x.tag, x.value))


def compose_files(st):
    files = ["compose.yaml", *st.get("overlays", [])]
    if st["env"] != core.MAIN:
        files.append(str(state.state_dir(st["env"]) / "override.yaml"))
    return [a for f in files for a in ("-f", f)]


def host_env(st):
    if st["env"] == core.MAIN or st.get("slot") is None:
        return {}
    return {"GA4_MOCK_PORT": str(ports.feature_port(ports.GA4_MOCK, st["slot"])), "EVAL_ANALYTICS_EXPORT_HOST_DIR": str(state.state_dir(st["env"]) / "eval-export")}


def compose(st, *args, check=True, capture=False):
    return core.run(["docker", "compose", "-p", st["project"], *compose_files(st), *args], cwd=st["src"], check=check, capture=capture,
               env={**os.environ, **host_env(st)})


def compose_up(st, services, retry_wait=UP_RETRY_WAIT):
    if compose(st, "up", "-d", "--no-build", *services, check=False).returncode == 0:
        return
    print(f"agora-env: compose up failed, retrying once in {retry_wait}s", file=sys.stderr)
    time.sleep(retry_wait)
    compose(st, "up", "-d", "--no-build", *services)


def config(src, overlays):
    files = [a for f in ["compose.yaml", *overlays] for a in ("-f", f)]
    raw = core.out(["docker", "compose", *files, "--profile", "*", "config", "--format", "json"], cwd=src)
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
    env = {**core.for_service(CODE_DEFAULTS, name), **(svc.get("environment") or {})}
    for k, v in env.items():
        if k in NOT_DEPS or v is None:
            continue
        if name == core.runtime("gateway") and GATEWAY_FANOUT.match(k):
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


def merge_overlays(prev, extra):
    merged = []
    for o in [*(default_overlays() if prev is None else prev), *(extra or [])]:
        if o not in merged:
            merged.append(o)
    return merged


def frontend_args(name, pm):
    url = {
        "gw": f"http://localhost:{pm.get(8080, 8080)}",
        "media": f"http://localhost:{pm.get(9000, 9000)}/listing-images",
        "buyer": f"http://localhost:{pm.get(3000, 3000)}",
        "seller": f"http://localhost:{pm.get(3001, 3001)}",
    }
    return {k: url.get(v, v) for k, v in core.for_service(FRONTEND_ARGS, name).items()}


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
        current = {**{k: v for k, v in core.for_service(CODE_DEFAULTS, name).items() if k not in (s.get("environment") or {})}, **declared}
        changed = {k: ports.rewrite_local(v, pm) for k, v in current.items() if ports.rewrite_local(v, pm) != v}
        changed.update({k: f"http://localhost:{pm.get(port, port)}" for k, port in core.for_service(FRONTEND_ORIGINS, name).items()})
        if name == "redpanda":
            changed["RPK_BROKERS"] = RPK_BROKERS
        if changed:
            o["environment"] = changed
        if name == "redpanda" and s.get("command"):
            o["command"] = [ports.rewrite_local(c, pm).replace("external://localhost:", "external://127.0.0.1:") for c in s["command"]]
        if base_image(s) in built:
            o["image"] = f"{base_image(s)}:{env}"
            if s.get("build") and core.is_frontend(name):
                o["build"] = {"args": frontend_args(name, pm)}
        if o:
            out_services[name] = o
    return {"services": out_services}


def write_dc_wrapper(st):
    d = state.state_dir(st["env"])
    d.mkdir(parents=True, exist_ok=True)
    files = " ".join(f"'{a}'" for a in compose_files(st))
    w = d / "dc.sh"
    exports = "".join(f"export {k}='{v}'\n" for k, v in host_env(st).items())
    w.write_text(f"#!/bin/sh\n{exports}cd '{st['src']}' || exit 1\nexec docker compose -p '{st['project']}' {files} \"$@\"\n")
    w.chmod(0o755)
    return w


def is_job(svc):
    return bool(JOB_PROFILES & set(svc.get("profiles") or []))


def container(st, name):
    return f"{st['project']}-{name}-1"


def running_services(st):
    return set(compose(st, "ps", "--services", capture=True).stdout.split())
