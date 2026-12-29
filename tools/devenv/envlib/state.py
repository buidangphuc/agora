import contextlib
import fcntl
import json
import os
import re
import sys
import time
from pathlib import Path

from envlib import core

STATE_ROOT = Path(os.environ.get("AGORA_ENV_HOME", Path.home() / ".cache" / "agora-env"))


def state_dir(env):
    return STATE_ROOT / env


def load_state(env):
    p = state_dir(env) / "state.json"
    if not p.exists() and env == core.MAIN:
        return {"env": env, "project": core.MAIN_PROJECT, "src": str(core.REPO), "branch": "main", "slot": None, "overlays": [], "ports": {}, "owners": []}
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
