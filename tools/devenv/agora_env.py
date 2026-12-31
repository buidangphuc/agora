#!/usr/bin/env python3
import argparse
import fcntl
import json
import shutil
import sys
from pathlib import Path

import yaml

from envlib import builds, compose, core, e2e, ports, seed, state
from envlib.builds import gen_stubs  # noqa: F401
from envlib.core import REPO, run, unit_map  # noqa: F401
from envlib.cluster import REGISTRY, image_exists, images_lock, kube, push_image, registry  # noqa: F401


def cmd_plan(a, overlays=None):
    src = Path(a.src or core.REPO).resolve()
    core.unit_map(src)
    services = compose.config(src, overlays or compose.default_overlays())
    names = list(a.services or [])
    files = builds.branch_changed_files(src)
    changed = builds.changed_builders(services, src, files)
    if not names and not changed:
        sys.exit(f"agora-env: give --services (no service differs from {core.BASE_REF})")
    named = set(builds.resolve_builders(services, names, src))
    start = {core.runtime("gateway")} | named | set(a.with_ or [])
    changed = builds.wanted_builders(services, src, files, changed, start, a.with_optional)
    builders = named | changed
    for o in builders:
        start.update(compose.image_users(services, o))
    run_set = sorted(compose.closure(services, start, a.with_optional))
    web = {n for n in run_set if core.is_frontend(n) and services[n].get("build")}
    return src, services, builds.one_per_image(services, builders | web, src), run_set


def cmd_plan_print(a):
    _, _, owners, run_set = cmd_plan(a)
    print("build:", " ".join(owners))
    print("run:  ", " ".join(run_set))


def cmd_up(a):
    env = core.slug(a.env)
    if env in (core.MAIN, core.MAIN_PROJECT):
        sys.exit(f"agora-env: {env} names the main env: docker compose up -d --build in a checkout of main")
    with state.env_lock(env, "up"):
        up(a, env)


def refuse_takeover(env, prev, src, force):
    owner = Path(prev["src"]) if prev.get("src") else None
    if owner and owner != src and owner.is_dir() and not force:
        sys.exit(f"agora-env: env {env} belongs to {owner}; choose another name, or pass --force to take it over")


def up(a, env):
    prev = json.loads((state.state_dir(env) / "state.json").read_text()) if (state.state_dir(env) / "state.json").exists() else {}
    refuse_takeover(env, prev, Path(a.src or core.REPO).resolve(), a.force)
    core.unit_map(a.src or core.REPO)
    overlays = compose.merge_overlays(prev.get("overlays"), a.overlay)
    src, services, owners, run_set = cmd_plan(a, overlays)
    branch = core.out(["git", "rev-parse", "--abbrev-ref", "HEAD"], cwd=src).strip()
    with state.file_lock("slots", fcntl.LOCK_EX):
        slot = ports.free_slot() if prev.get("slot") is None else prev["slot"]
        pm = ports.port_map(services, slot)
        st = {"env": env, "project": env, "src": str(src), "branch": a.branch or branch, "slot": slot, "ready": False,
              "owners": sorted(set(prev.get("owners", [])) | set(owners)), "services": sorted(set(prev.get("services", [])) | set(run_set)),
              "overlays": overlays, "ports": {str(k): v for k, v in pm.items()}}
        if prev.get("recsys_seeded"):
            st["recsys_seeded"] = prev["recsys_seeded"]
        state.save_state(st)
    (state.state_dir(env) / "override.yaml").write_text(yaml.dump(compose.make_override(env, services, st["owners"], pm), sort_keys=False))
    compose.write_dc_wrapper(st)
    builds.check_images(services, st["services"], st["owners"], env)
    old = [] if a.no_build else builds.build(st, services, owners)
    compose.compose_up(st, [n for n in st["services"] if not compose.is_job(services.get(n, {}))])
    if core.runtime("gateway") in st["services"]:
        compose.compose(st, "restart", core.runtime("gateway"), capture=True)
    if {core.runtime("recsys"), core.runtime("analytics")} <= set(st["services"]) and not st.get("recsys_seeded"):
        run_id = seed.seed_recsys(st)
        if run_id:
            st["recsys_seeded"] = run_id
            state.save_state(st)
            if a.seed_wait:
                seed.wait_recsys_export(st, services, run_id, a.seed_wait)
    builds.drop_unused(old)
    st["ready"] = True
    state.save_state(st)
    print(f"env {env} up: project {env}, gateway http://localhost:{pm.get(8080)}, frontend http://localhost:{pm.get(3000)}")


def cmd_wait_seed(a):
    with state.env_lock(core.slug(a.env), "wait-seed", shared=True):
        wait_seed(a)


def wait_seed(a):
    st = state.load_state(core.slug(a.env))
    run_id = st.get("recsys_seeded")
    if not isinstance(run_id, str):
        sys.exit(f"agora-env: env {st['env']} has no recorded recsys seed run (up seeds it when the recsys unit is in the env)")
    core.unit_map(st["src"])
    services = compose.config(st["src"], st.get("overlays", []))
    sys.exit(0 if seed.wait_recsys_export(st, services, run_id, a.timeout) else 1)


def cmd_e2e_env(a):
    st = state.load_state(core.slug(a.env) if a.env != core.MAIN else core.MAIN)
    for k, v in e2e.e2e_exports(st).items():
        print(f"export {k}='{v}'")


def cmd_e2e(a):
    args = list(a.pytest)
    if args and args[0] == "--":
        args = args[1:]
    if not args and not a.all:
        sys.exit("agora-env: give test paths, or --all for the full suite")
    env = core.slug(a.env) if a.env != core.MAIN else core.MAIN
    with state.env_lock(env, "e2e", shared=not a.with_overlays):
        st = state.load_state(env)
        e2e.check_testable(st)
        wt = Path(a.wt or st["src"]).resolve()
        args = e2e.e2e_paths(args)
        e2e.wait_ready(st)
        code = e2e.e2e_with_overlays(st, wt, args) if a.with_overlays else e2e.run_pytest(st, wt, args)
    sys.exit(code)


def cmd_dc(a):
    st = state.load_state(core.slug(a.env) if a.env != core.MAIN else core.MAIN)
    args = a.args[1:] if a.args and a.args[0] == "--" else a.args
    sys.exit(compose.compose(st, *args, check=False).returncode)


def cmd_down(a):
    env = core.slug(a.env)
    if env in (core.MAIN, core.MAIN_PROJECT):
        sys.exit("agora-env: refusing to remove main")
    if not state.state_dir(env).is_dir() and not a.force:
        sys.exit(f"agora-env: no env {env!r}; to remove the compose project {env!r} with its volumes anyway, pass --force")
    with state.env_lock(env, "down"):
        down(env)


def down(env):
    p = state.state_dir(env) / "state.json"
    if p.exists() and Path(state.load_state(env)["src"]).is_dir():
        compose.compose(state.load_state(env), "down", "-v", "--remove-orphans", check=False)
    else:
        core.run(["docker", "compose", "-p", env, "down", "-v", "--remove-orphans"], check=False)
    label = f"label=com.docker.compose.project={env}"
    left = core.out(["docker", "ps", "-aq", "--filter", label]).split()
    if left:
        core.run(["docker", "rm", "-f", *left], check=False, capture=True)
    vols = core.out(["docker", "volume", "ls", "-q", "--filter", label]).split()
    if vols and core.run(["docker", "volume", "rm", *vols], check=False, capture=True).returncode != 0:
        print(f"agora-env: some volumes of {env} are still in use: {' '.join(vols)}", file=sys.stderr)
    imgs = builds.env_images(env)
    if imgs:
        core.run(["docker", "rmi", *imgs], check=False)
    shutil.rmtree(state.state_dir(env), ignore_errors=True)
    print(f"env {env} removed ({len(imgs)} images)")


def cmd_gc(a):
    live = {p.parent.name for p in state.STATE_ROOT.glob("*/state.json")}
    used = builds.ids_in_use()
    names = builds.image_re()
    removed = []
    for line in core.out(["docker", "images", "--format", "{{.Repository}}:{{.Tag}} {{.ID}}"]).splitlines():
        ref, iid = line.split()
        repo, tag = ref.rsplit(":", 1)
        if not names.match(repo) or tag == core.MAIN_TAG or tag in live or tag == "<none>":
            continue
        full = builds.image_id(ref)
        if full in used:
            continue
        if a.apply:
            core.run(["docker", "rmi", ref], check=False, capture=True)
        removed.append(ref)
    print(("removed" if a.apply else "would remove") + f" images: {' '.join(removed) or '-'}")
    if a.apply:
        core.run(["docker", "builder", "prune", "-f", "--filter", f"until={a.keep}"])
    else:
        print(f"would prune build cache older than {a.keep}")
    branches = set(core.out(["git", "for-each-ref", "--format=%(refname:short)", "refs/heads"], cwd=core.REPO).split())
    for env in sorted(live - {core.MAIN}):
        b = state.load_state(env).get("branch")
        if b and b not in branches:
            print(f"env {env}: branch {b} is gone -> agora_env.py down {env}")


def cmd_ls(a):
    for p in sorted(state.STATE_ROOT.glob("*/state.json")):
        st = json.loads(p.read_text())
        if a.porcelain:
            if st["env"] != core.MAIN:
                print(f"{st['env']} {st.get('branch') or '-'}")
            continue
        pm = st.get("ports") or {}
        print(f"{st['env']:<24} project={st['project']:<20} branch={st.get('branch')} gateway=:{pm.get('8080', 8080)} owners={','.join(st.get('owners', [])) or '-'}")


def parser():
    ap = argparse.ArgumentParser(prog="agora_env.py")
    sub = ap.add_subparsers(dest="cmd", required=True)

    def scope(p):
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
    p.add_argument("--seed-wait", type=int, default=seed.RECSYS_EXPORT_WAIT)
    p.add_argument("--force", action="store_true")
    p.set_defaults(fn=cmd_up)
    p = sub.add_parser("wait-seed")
    p.add_argument("env")
    p.add_argument("--timeout", type=int, default=seed.RECSYS_EXPORT_WAIT)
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
    p = sub.add_parser("gc")
    p.add_argument("--apply", action="store_true")
    p.add_argument("--keep", default="72h")
    p.set_defaults(fn=cmd_gc)
    p = sub.add_parser("ls")
    p.add_argument("--porcelain", action="store_true")
    p.set_defaults(fn=cmd_ls)
    return ap


def main():
    a = parser().parse_args()
    a.fn(a)


if __name__ == "__main__":
    main()
