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
sys.path.insert(0, str(ROOT / "tools" / "asdlc"))
import units  # noqa: E402

REAL = units.load(ROOT)
OLD = REAL.unit("payment")
E2E = REAL.path("e2e")
NEW_PATH = "contexts/payment/ledger"
NEW = "ledger"
NEW_MIGRATIONS = f"contexts/payment/migrations/{NEW}"
TOOLS = ("tools/", f"{E2E}/scripts/", ".claude/")
TEXT = {".yaml", ".yml", ".md", ".json", ".toml", ".sh", ".example", ".txt"}
DEPLOYMENT = ("AGENTS.md", units.COMPOSE, f"{E2E}/compose/", f"{REAL.path('gitops')}/envs/", f"{REAL.path('gitops')}/services/")
OPEN_CHANGE = "scratch-open-change"
SLICES = "plans/x/slices.yaml"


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
    git(root, "config", "maintenance.auto", "false")
    git(root, "add", "-A", "-f")


def add_open_change(root: Path) -> None:
    features = yaml.safe_load((root / OLD.path / "FEATURES.yaml").read_text(encoding="utf-8"))["features"]
    unit_verified = next(f["title"] for f in features if f["status"] == "not-testable")
    automated = next(f["title"] for f in features if f["status"] == "automated")
    change = root / "openspec/changes" / OPEN_CHANGE
    (change / "specs/scratch-capability").mkdir(parents=True)
    (change / "proposal.md").write_text("## Why\n\nAn open change about the unit that moves.\n")
    (change / "tasks.md").write_text("- [ ] 1.1 Move the unit\n")
    (change / "specs/scratch-capability/spec.md").write_text(
        "## ADDED Requirements\n\n### Requirement: The unit keeps its proofs\n\nThe unit SHALL keep its proofs.\n\n"
        f"#### Scenario: {automated}\n- **WHEN** the unit moves\n- **THEN** its e2e proof is found\n\n"
        f"#### Scenario: {unit_verified}\n- **WHEN** the unit moves\n- **THEN** its unit proof is found\n"
        f"- **VERIFIED BY**: `{OLD.id}` `internal`\n"
    )


def add_plan(root: Path) -> None:
    add_open_change(root)
    proposal = root / "openspec/changes" / OPEN_CHANGE / "proposal.md"
    proposal.write_text(f"{proposal.read_text()}\ninitiative: x\n")
    (root / SLICES).parent.mkdir(parents=True)
    (root / SLICES).write_text(
        f"initiative: x\nslices:\n  - id: {OPEN_CHANGE}\n    owner: {OLD.id}\n    depends_on: []\n"
    )


def move_directory(root: Path) -> None:
    (root / NEW_PATH).parent.mkdir(parents=True, exist_ok=True)
    (root / OLD.path).rename(root / NEW_PATH)
    (root / OLD.migrations).rename(root / NEW_MIGRATIONS)


def rewrite_references(root: Path) -> None:
    folder = re.compile(rf"(?<![\w/-]){re.escape(OLD.path)}(?=/)|(?<=\./){re.escape(OLD.path)}(?=/|\s|$)|(?<=UNIT: ){re.escape(OLD.path)}$", re.M)
    image = re.compile(rf"(?<![\w-]){re.escape(OLD.images[0])}(?=:local)")
    name = re.compile(rf"(?<![\w/.-]){re.escape(OLD.name)}(?![\w/.]|-provider)")
    for path in root.rglob("*"):
        rel = path.relative_to(root).as_posix()
        if rel.startswith((".git/", "units.yaml", *TOOLS)) or not path.is_file() or path.suffix not in TEXT:
            continue
        text = path.read_text(encoding="utf-8", errors="surrogateescape")
        new = folder.sub(NEW_PATH, text)
        if rel.startswith(DEPLOYMENT):
            new = name.sub(NEW, image.sub(f"agora-{NEW}", new))
        if new != text:
            path.write_text(new, encoding="utf-8", errors="surrogateescape")
    charts = root / REAL.path("gitops") / "services"
    (charts / f"{OLD.name}.yaml").rename(charts / f"{NEW}.yaml")


def update_map(root: Path) -> None:
    data = yaml.safe_load((root / units.MAP).read_text(encoding="utf-8"))
    moved = {**data["units"][OLD.id], "path": NEW_PATH, "name": NEW}
    data["units"] = {(NEW if k == OLD.id else k): (moved if k == OLD.id else v) for k, v in data["units"].items()}
    for unit in data["units"].values():
        unit["calls"] = {(NEW if k == OLD.id else k): v for k, v in unit["calls"].items()}
    data["inputs"] = {
        (NEW if k == OLD.id else k): [path.replace(f"{{{OLD.id}}}", f"{{{NEW}}}") for path in paths]
        for k, paths in data["inputs"].items()
    }
    (root / units.MAP).write_text(yaml.safe_dump(data, sort_keys=False), encoding="utf-8")


def run(root: Path, *cmd: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run([sys.executable, *cmd], cwd=root, capture_output=True, text=True, timeout=300)


BUILDERS = """
import json, sys
sys.path.insert(0, "tools/devenv")
from pathlib import Path
import yaml
import agora_env
src, changed = Path(".").resolve(), sys.argv[1]
services = yaml.safe_load((src / agora_env.units.COMPOSE).read_text())["services"]
for service in services.values():
    build = service.get("build")
    if build:
        build = {"context": build} if isinstance(build, str) else build
        args = build.get("args") or {}
        args = dict(a.split("=", 1) for a in args) if isinstance(args, list) else args
        service["build"] = {**build, "args": args, "context": str(src / build["context"])}
agora_env.unit_map(src)
print(json.dumps(sorted(agora_env.changed_builders(services, src, [changed]))))
"""


def probes(root: Path, path: str, name: str) -> dict:
    """What the tools that need a commit or a changed file pick for the unit at `path`."""
    test = root / path / "internal/probe_test.go"
    test.write_text("package internal\n\nfunc TestProbe(t *testing.T) {}\n")
    git(root, "add", "-A", "-f")
    git(root, "commit", "-q", "--no-verify", "-m", "probe")
    red = subprocess.run(["bash", "tools/asdlc/red_first.sh", "--base", "HEAD~1", "--dry-run"], cwd=root, capture_output=True, text=True)
    assert red.returncode == 0 and not red.stderr, red.stderr
    jobs = subprocess.run(
        ["bash", "tools/asdlc/ci_local.sh", "go"], cwd=root, capture_output=True, text=True,
        env={**os.environ, "PATH": f"{fake_go(root)}:{os.environ['PATH']}", "HOME": str(root), "BASE": "HEAD~1", "DOCKER_HOST": "none"},
    )
    assert jobs.returncode == 0, f"{jobs.stdout}\n{jobs.stderr}"
    slices = run(root, "tools/asdlc/cross_change_check.py", "--slices", SLICES)
    builders = run(root, "-c", BUILDERS, f"{path}/main.go")
    assert builders.returncode == 0, builders.stderr
    return {
        "red_first": [line.replace(path, "UNIT") for line in red.stdout.splitlines() if line.startswith("WOULD RUN")],
        "ci_local": [line.replace(path, "UNIT").replace(f"--- {name}", "--- ID") for line in jobs.stdout.splitlines() if line.startswith("--- ")],
        "cross_change": (slices.returncode, slices.stdout.replace(OLD.id, "UNIT").replace(f"`{NEW}`", "`UNIT`")),
        "changed_builders": [re.sub(rf"^{re.escape(name)}(?=$|-)", "UNIT", b) for b in json.loads(builders.stdout)],
    }


def fake_go(root: Path) -> Path:
    tools = root.parent / "bin"
    tools.mkdir(exist_ok=True)
    for tool in ("go", "gofmt", "buf"):
        (tools / tool).write_text("#!/bin/sh\n")
        (tools / tool).chmod(0o755)
    (tools / "python3").write_text(f'#!/bin/sh\nexec "{sys.executable}" "$@"\n')
    (tools / "python3").chmod(0o755)
    return tools


CHECKS = {
    "units": ("tools/asdlc/units.py", "--check"),
    "features": (f"{E2E}/scripts/features.py", "--strict"),
    "spec_sync": (f"{E2E}/scripts/spec_sync.py", OPEN_CHANGE, "--strict"),
    "repo_doctor": ("tools/asdlc/repo_doctor.py",),
    "routing": ("tools/asdlc/asdlc_config.py", "--check"),
}


def observed(root: Path) -> dict:
    routed = json.loads(run(root, "tools/asdlc/asdlc_config.py", "--routed").stdout)
    covered = run(root, "-c", "import sys; sys.path.insert(0, 'tools/asdlc'); from pathlib import Path; "
                  "from kev_eval import common; print(len(common.load_covered_by(Path('.'))))")
    mocks = run(root, "tools/asdlc/no_self_mock.py")
    features = run(root, *CHECKS["features"])
    return {
        "counts": yaml.safe_load(run(root, "tools/asdlc/units.py", "--counts").stdout),
        "routed": {tag: sorted(f.replace(f"{OLD.path}/", f"{NEW_PATH}/", 1).replace(f"{OLD.migrations}/", f"{NEW_MIGRATIONS}/", 1) for f in found) for tag, found in routed.items()},
        "covered_by": covered.stdout,
        "scanned_for_mocks": mocks.stderr,
        "coverage": features.stdout.split("Totals:")[1],
        "spec_sync": run(root, *CHECKS["spec_sync"]).stdout,
    }


@pytest.fixture(scope="module")
def before(tmp_path_factory) -> dict:
    root = tmp_path_factory.mktemp("before") / "tree"
    copy_tree(root)
    add_open_change(root)
    return observed(root)


@pytest.fixture
def scratch(tmp_path: Path) -> Path:
    root = tmp_path / "tree"
    copy_tree(root)
    add_open_change(root)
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
        [sys.executable, "tools/asdlc/units.py", "--affected", "--kind", "go"], cwd=scratch, input=f"{NEW_PATH}/main.go\n",
        capture_output=True, text=True,
    )
    assert affected.stdout == f"{NEW} {NEW_PATH}\n"


def test_tools_that_read_changed_files_pick_a_moved_and_renamed_unit(tmp_path):
    root = tmp_path / "tree"
    copy_tree(root)
    add_plan(root)
    git(root, "add", "-A", "-f")
    git(root, "commit", "-q", "--no-verify", "-m", "base")
    old = probes(root, OLD.path, OLD.name)
    assert old["red_first"] and old["changed_builders"]
    assert old["cross_change"] == (0, f"build order: {OPEN_CHANGE}\ncross_change_check: OK\n")
    assert old["ci_local"] == ["--- ID (UNIT)", "--- ID: PASS"]
    git(root, "rm", "-q", "-f", f"{OLD.path}/internal/probe_test.go")
    move_directory(root)
    rewrite_references(root)
    update_map(root)
    slices = root / SLICES
    slices.write_text(re.sub(rf"(?m)(owner:\s*){re.escape(OLD.id)}\b", rf"\g<1>{NEW}", slices.read_text()))
    git(root, "add", "-A", "-f")
    git(root, "commit", "-q", "--no-verify", "-m", "move")
    assert probes(root, NEW_PATH, NEW) == old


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
    assert re.search(r"routed_files\.payment: \d+ is under the floor", out.stderr), out.stderr
