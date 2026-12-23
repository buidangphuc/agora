"""Red test of the unit map: move and rename one unit in a scratch copy, with and without updating units.yaml."""
import json
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "scripts"))
import units  # noqa: E402

REAL = units.load(ROOT)
OLD = REAL.unit("order")
E2E = REAL.path("e2e")
NEW_PATH = OLD.target_path or "contexts/payment/order"
TOOLS = ("scripts/", f"{E2E}/scripts/", ".claude/")
TEXT = {".yaml", ".yml", ".md", ".json", ".toml", ".sh", ".example", ".txt"}
DEPLOYMENT = ("AGENTS.md", units.COMPOSE, f"{E2E}/compose/", f"{REAL.path('gitops')}/envs/")
OPEN_CHANGE = "order-hold-recovery"


def git(root: Path, *args: str) -> str:
    env = {**os.environ, "GIT_CONFIG_GLOBAL": "/dev/null"}
    cmd = ["git", "-C", str(root), "-c", "user.email=t@t", "-c", "user.name=t", *args]
    return subprocess.run(cmd, capture_output=True, text=True, check=True, env=env).stdout


def copy_tree(root: Path) -> None:
    names = git(ROOT, "ls-files", "-z", "--cached", "--others", "--exclude-standard").split("\0")
    for name in filter(None, names):
        source = ROOT / name
        if source.is_file() and not name.endswith("/.venv"):
            (root / name).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(source, root / name)
    git(root, "init", "-q")
    git(root, "add", "-A", "-f")


def move_directory(root: Path) -> None:
    (root / NEW_PATH).parent.mkdir(parents=True, exist_ok=True)
    (root / OLD.path).rename(root / NEW_PATH)


def rewrite_references(root: Path) -> None:
    folder = re.compile(rf"(?<![\w/-]){re.escape(OLD.path)}(?=/)|(?<=\./){re.escape(OLD.path)}(?=/|\s|$)", re.M)
    image = re.compile(rf"(?<![\w-]){re.escape(OLD.images[0])}(?=:local)")
    name = re.compile(rf"(?<![\w/-]){re.escape(OLD.name)}(?![\w/])")
    for path in root.rglob("*"):
        rel = path.relative_to(root).as_posix()
        if rel.startswith((".git/", "units.yaml", *TOOLS)) or not path.is_file() or path.suffix not in TEXT:
            continue
        text = path.read_text(encoding="utf-8", errors="surrogateescape")
        new = folder.sub(NEW_PATH, text)
        if rel.startswith(DEPLOYMENT):
            new = name.sub("order", image.sub("agora-order", new))
        if new != text:
            path.write_text(new, encoding="utf-8", errors="surrogateescape")
    charts = root / REAL.path("gitops") / "envs/services"
    (charts / f"{OLD.name}.yaml").rename(charts / "order.yaml")
    up = "../" * len(Path(NEW_PATH).parts)
    for config in (root / NEW_PATH).glob("buf.gen*.yaml"):
        config.write_text(re.sub(r"directory: (\.\./)+", f"directory: {up}", config.read_text()))


def update_map(root: Path) -> None:
    data = yaml.safe_load((root / units.MAP).read_text(encoding="utf-8"))
    moved = {k: v for k, v in data["units"][OLD.id].items() if k not in ("target_path", "target_id")}
    moved.update(path=NEW_PATH, name="order")
    data["units"] = {("order" if k == OLD.id else k): (moved if k == OLD.id else v) for k, v in data["units"].items()}
    for unit in data["units"].values():
        unit["calls"] = {("order" if k == OLD.id else k): v for k, v in unit["calls"].items()}
    (root / units.MAP).write_text(yaml.safe_dump(data, sort_keys=False), encoding="utf-8")


def run(root: Path, *cmd: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run([sys.executable, *cmd], cwd=root, capture_output=True, text=True, timeout=300)


CHECKS = {
    "units": ("scripts/units.py", "--check"),
    "features": (f"{E2E}/scripts/features.py", "--strict"),
    "spec_sync": (f"{E2E}/scripts/spec_sync.py", OPEN_CHANGE, "--strict"),
    "repo_doctor": ("scripts/repo_doctor.py",),
    "routing": ("scripts/asdlc_config.py", "--check"),
}


def observed(root: Path) -> dict:
    routed = json.loads(run(root, "scripts/asdlc_config.py", "--routed").stdout)
    covered = run(root, "-c", "import sys; sys.path.insert(0, 'scripts/asdlc'); from pathlib import Path; "
                  "from kev_eval import common; print(len(common.load_covered_by(Path('.'))))")
    mocks = run(root, "scripts/asdlc/no_self_mock.py")
    features = run(root, *CHECKS["features"])
    return {
        "counts": yaml.safe_load(run(root, "scripts/units.py", "--counts").stdout),
        "routed": {tag: sorted(f.replace(f"{OLD.path}/", f"{NEW_PATH}/", 1) for f in found) for tag, found in routed.items()},
        "covered_by": covered.stdout,
        "scanned_for_mocks": mocks.stderr,
        "coverage": features.stdout.split("Totals:")[1],
        "spec_sync": run(root, *CHECKS["spec_sync"]).stdout,
    }


@pytest.fixture(scope="module")
def before() -> dict:
    return observed(ROOT)


@pytest.fixture
def scratch(tmp_path: Path) -> Path:
    root = tmp_path / "tree"
    copy_tree(root)
    move_directory(root)
    return root


def test_every_tool_finds_a_moved_and_renamed_unit_with_equal_counts(scratch, before):
    rewrite_references(scratch)
    update_map(scratch)
    git(scratch, "add", "-A", "-f")
    for name, cmd in CHECKS.items():
        out = run(scratch, *cmd)
        assert out.returncode == 0, f"{name}\n{out.stdout[-3000:]}\n{out.stderr[-3000:]}"
    after = observed(scratch)
    for key, value in before.items():
        assert after[key] == value, key
    affected = subprocess.run(
        [sys.executable, "scripts/units.py", "--affected", "--kind", "go"], cwd=scratch, input=f"{NEW_PATH}/main.go\n",
        capture_output=True, text=True,
    )
    assert affected.stdout == f"order {NEW_PATH}\n"


def test_every_tool_fails_when_the_map_does_not_follow_the_move(scratch):
    git(scratch, "add", "-A", "-f")
    for name, cmd in CHECKS.items():
        if name == "routing":
            continue
        out = run(scratch, *cmd)
        assert out.returncode != 0, f"{name}\n{out.stdout[-3000:]}"
        assert OLD.path in out.stdout + out.stderr, name


def test_routing_fails_when_a_unit_with_risk_moves_and_the_map_does_not_follow(tmp_path):
    root = tmp_path / "tree"
    copy_tree(root)
    path = REAL.path("payment")
    (root / "moved").mkdir()
    (root / path).rename(root / "moved/payment")
    git(root, "add", "-A", "-f")
    out = run(root, *CHECKS["routing"])
    assert out.returncode != 0
    assert "routed_files.payment: 0 is under the floor" in out.stderr
