import re
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

REPO = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(REPO / "tools" / "asdlc"))
import units  # noqa: E402

MAIN = "main"
MAIN_PROJECT = "agora"
MAIN_TAG = "local"
BASE_REF = "origin/main"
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


def for_service(table, name):
    unit = unit_map().by_name(name)
    return table.get(unit.final_id, {}) if unit else {}


def is_frontend(name):
    unit = unit_map().by_name(name)
    return unit is not None and unit.kind == "web"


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


def wait_http(url, timeout=120):
    end = time.time() + timeout
    while time.time() < end:
        try:
            with urllib.request.urlopen(url, timeout=5):
                return True
        except (urllib.error.URLError, OSError):
            time.sleep(2)
    return False
