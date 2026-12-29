import os
import re
import sys
import tempfile
import time
from pathlib import Path

from envlib import compose, core


def image_re():
    images = "|".join(re.escape(i) for u in core.unit_map().units.values() for i in u.images)
    return re.compile(rf"^(?:agora-[a-z0-9-]+|(?:{images})(?:-[a-z0-9-]+)?)$")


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
    affected = {d for u in core.unit_map(src).affected(files) for d in build_dirs(u)}
    owners = set()
    for n, s in services.items():
        if not s.get("build"):
            continue
        d = compose.build_dir(src, s)
        inputs = [*([d] if d else []), *named_contexts(src, s)]
        if d in affected or any(f.startswith(i + "/") for f in files for i in inputs):
            owners.add(n)
    return owners


def is_main_service(src, services, name):
    unit = core.unit_map(src).by_path(compose.build_dir(src, services[name]))
    return unit is not None and unit.name == name


def one_per_image(services, names, src):
    by_image = {}
    for n in sorted(names, key=lambda n: (not is_main_service(src, services, n), n)):
        by_image.setdefault(compose.base_image(services[n]), n)
    return sorted(by_image.values())


def branch_changed_files(src, ref=core.BASE_REF):
    mb = core.run(["git", "merge-base", ref, "HEAD"], cwd=src, check=False, capture=True)
    if mb.returncode != 0:
        print(f"agora-env: no merge-base with {ref} in {src}; building only --services", file=sys.stderr)
        return []
    tracked = core.out(["git", "diff", "--name-only", mb.stdout.strip()], cwd=src).split()
    untracked = core.out(["git", "ls-files", "--others", "--exclude-standard"], cwd=src).split()
    return sorted(set(tracked) | set(untracked))


def resolve_builders(services, names, src):
    by_dir = {}
    for n, s in services.items():
        d = compose.build_dir(src, s) if s.get("build") else None
        if d:
            by_dir.setdefault(d, []).append(n)
    res = set()
    for n in names:
        unit = core.unit_map(src).find(n) or core.unit_map(src).by_path(n)
        found = {n} if n in services and services[n].get("build") else set(by_dir.get(n, []))
        dirs = build_dirs(unit) if unit else []
        found.update(b for d in (dirs[1:] if found else dirs) for b in by_dir.get(d, []))
        if not found:
            sys.exit(f"agora-env: {n!r} is not a buildable compose service or repo dir")
        res |= found
    return sorted(res)


def gen_stubs(src, name):
    if not name:
        return
    d = Path(src) / name
    unit = core.unit_map(src).by_path(name)
    if unit and unit.kind == "web":
        modules = Path(src) / "node_modules"
        if not modules.is_dir() or modules.is_symlink():
            core.run(["npm", "ci", "--no-audit", "--no-fund"], cwd=src)
        core.run(["buf", "generate"], cwd=Path(src) / core.unit_map().path("web-contract"), env={**os.environ, "PATH": f"{modules}/.bin:{os.environ['PATH']}"})
        return
    if unit and unit.kind == "go":
        d = Path(src) / core.unit_map(src).path("proto")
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
        core.run(["buf", "generate", "--template", f.name], cwd=d, env={**os.environ, "PATH": f"{Path.home()}/go/bin:{os.environ['PATH']}"})
    finally:
        os.unlink(f.name)


def image_id(ref):
    res = core.run(["docker", "image", "inspect", "-f", "{{.Id}}", ref], check=False, capture=True)
    return res.stdout.strip() if res.returncode == 0 else None


def ids_in_use():
    res = core.run(["docker", "ps", "-a", "--format", "{{.ID}}"], capture=True)
    ids = res.stdout.split()
    if not ids:
        return set()
    return set(core.run(["docker", "inspect", "-f", "{{.Image}}", *ids], check=False, capture=True).stdout.split())


def drop_unused(ids):
    used = ids_in_use()
    for i in ids:
        if i and i not in used:
            core.run(["docker", "rmi", i], check=False, capture=True)
            print(f"removed old image {i[7:19]}")


def build(st, services, owners):
    tag = core.MAIN_TAG if st["env"] == core.MAIN else st["env"]
    old = {}
    for o in owners:
        ref = f"{compose.base_image(services[o])}:{tag}"
        old[o] = image_id(ref)
        gen_stubs(st["src"], compose.build_dir(st["src"], services[o]))
        t0 = time.time()
        args = [x for k, v in compose.frontend_args(o, {}).items() for x in ("--build-arg", f"{k}={v}")] if st["env"] == core.MAIN else []
        compose.compose(st, "build", *args, o)
        print(f"built {ref} in {int(time.time() - t0)}s")
    return [i for o, i in old.items() if i and i != image_id(f"{compose.base_image(services[o])}:{tag}")]


def check_images(services, run_set, owners, env):
    built = {compose.base_image(services[o]) for o in owners}
    missing = []
    for n in run_set:
        img = services[n].get("image")
        if not img or compose.base_image(services[n]) in built:
            continue
        if ":" in img and image_id(img) is None and services[n].get("build"):
            missing.append(img)
    if missing:
        sys.exit(f"agora-env: main images missing for env {env}: {', '.join(sorted(set(missing)))} (docker compose build <service> in a checkout of main, or name them in --services)")


def wanted_builders(services, src, files, changed, start, with_optional):
    run_set = compose.closure(services, start | {n for n in changed if not services[n].get("profiles")}, with_optional)
    own = lambda n: any(f.startswith(f"{compose.build_dir(src, services[n])}/") for f in files)
    return {n for n in changed if not services[n].get("profiles") or own(n) or run_set & set(compose.image_users(services, n))}


def image_ref(st, services, name):
    s = services.get(name) or {}
    built = {compose.base_image(services[o]) for o in st.get("owners", []) if o in services}
    tag = st["env"] if st["env"] != core.MAIN and compose.base_image(s) in built else core.MAIN_TAG
    return f"{compose.base_image(s)}:{tag}"


def unit_image(st, services, uid):
    unit = core.unit_map().unit(uid)
    return image_ref(st, services, unit.name) if unit.name in services else f"{unit.images[0]}:{core.MAIN_TAG}"


def unit_services(services):
    names = [u.name for u in core.unit_map().of_kind(*core.units.SERVICE_KINDS)]
    return [n for n in services if not n.endswith("-migrate") and any(n == u or n.startswith(f"{u}-") for u in names)]


def env_images(env):
    names = image_re()
    res = core.out(["docker", "images", "--format", "{{.Repository}}:{{.Tag}}"])
    return sorted(r for r in res.split() if r.endswith(f":{env}") and names.match(r.rsplit(":", 1)[0]))
