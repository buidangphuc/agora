from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
WORKFLOW = ROOT / ".claude/skills/wave-build/wave.js"
SCRIPTS = ROOT / "tools/asdlc/wave"

RUNNER = """
const fs = require('fs')
const [file, args, reviews, build] = process.argv.slice(1)
const source = fs.readFileSync(file, 'utf8').replace('export const meta', 'const meta')
const AsyncFunction = Object.getPrototypeOf(async function () {}).constructor
const calls = []
const answers = JSON.parse(reviews)
const agent = async (prompt, opts) => {
  calls.push(opts.label)
  return opts.phase === 'Review' ? answers.shift() : { status: build, open: [] }
}
const parallel = thunks => Promise.all(thunks.map(t => t().catch(() => null)))
new AsyncFunction('args', 'agent', 'parallel', 'log', source)(JSON.parse(args), agent, parallel, () => {})
  .then(lanes => console.log(JSON.stringify({ stopped: lanes.map(l => l.stopped), calls })))
  .catch(error => { console.error(error.message); process.exit(3) })
"""

LANE = {"key": "A", "wt": "/a", "br": "a", "lens": "races", "stages": ["build it"]}
CLEAN = {"verdict": "approve", "findings": []}
MINOR = {"verdict": "approve", "findings": [{"severity": "minor"}]}
MAJOR = {"verdict": "changes", "findings": [{"severity": "major"}]}


def run_wave(lanes, reviews, build="done"):
    args = {"wave": 4, "plan": "plans/x", "base": "abc", "lanes": lanes}
    command = ["node", "-e", RUNNER, str(WORKFLOW), json.dumps(args), json.dumps(reviews), build]
    return subprocess.run(command, capture_output=True, text=True, timeout=30)


@pytest.mark.parametrize(
    ("reviews", "stopped", "calls"),
    [
        ([CLEAN], None, ["build:A", "review:A.1"]),
        ([MINOR], None, ["build:A", "review:A.1", "fix:A.1"]),
        ([MAJOR, CLEAN], None, ["build:A", "review:A.1", "fix:A.1", "review:A.2"]),
        ([MAJOR] * 3, "rounds", ["build:A", "review:A.1", "fix:A.1", "review:A.2", "fix:A.2", "review:A.3"]),
        ([None], "review", ["build:A", "review:A.1"]),
    ],
)
def test_a_lane_ends_approved_or_says_where_it_stopped(reviews, stopped, calls):
    result = run_wave([LANE], reviews)
    assert result.returncode == 0, result.stderr
    assert json.loads(result.stdout) == {"stopped": [stopped], "calls": calls}


def test_a_blocked_build_is_not_reviewed():
    result = run_wave([LANE], [], build="blocked")
    assert json.loads(result.stdout) == {"stopped": ["build"], "calls": ["build:A"]}


def test_a_lane_that_is_built_goes_on_with_its_review():
    lane = {**LANE, "built": LANE["stages"], "reports": [{"status": "done"}], "stages": []}
    assert json.loads(run_wave([lane], [CLEAN]).stdout) == {"stopped": [None], "calls": ["review:A.1"]}


@pytest.mark.parametrize("lanes", [[], [LANE, LANE], [{**LANE, "lens": ""}]])
def test_a_wave_with_wrong_lanes_is_refused(lanes):
    assert run_wave(lanes, []).returncode == 3


@pytest.mark.parametrize(("failing", "code"), [("", 0), ("repo", 1)])
def test_the_gate_fails_when_one_job_fails(tmp_path, failing, code):
    tree = tmp_path / "tree"
    (tree / "tools/asdlc").mkdir(parents=True)
    (tree / "e2e/.venv/bin").mkdir(parents=True)
    (tree / "e2e/.venv/bin/python").symlink_to(shutil.which("python3"))
    job = tree / "tools/asdlc/ci_local.sh"
    job.write_text('#!/usr/bin/env bash\n[ "$1" != "$FAILING" ]\n')
    job.chmod(0o755)
    subprocess.run(["git", "init", "-q", str(tree)], check=True)
    env = {**os.environ, "FAILING": failing, "LOG_DIR": str(tmp_path / "logs"), "DOCKER_HOST": "unix:///none"}
    command = [str(SCRIPTS / "gate.sh"), str(tree), "specs", "repo", "features"]
    result = subprocess.run(command, capture_output=True, text=True, env=env, timeout=30)
    assert result.returncode == code, result.stdout + result.stderr
    assert f"repo rc={code}" in result.stdout


@pytest.mark.parametrize(
    ("changed", "synced"),
    [
        ("contexts/ai/modelserve/x.py", ["contexts/ai/modelserve sync -q --frozen --python 3.12 --all-extras"]),
        ("contexts/analytics/forecast/x.py", ["contexts/analytics/forecast sync -q --frozen --python 3.12 --extra dev"]),
        (
            "contexts/ai/recsys/x.py",
            [
                "contexts/ai/featurestore sync -q --frozen --python 3.12 --all-extras",
                "contexts/ai/recsys sync -q --frozen --python 3.11 --all-extras",
            ],
        ),
        ("docs/x.md", []),
    ],
)
def test_the_tdd_job_gets_the_environment_of_each_changed_python_unit(tmp_path, changed, synced):
    tree = tmp_path / "tree"
    shutil.copytree(ROOT / "tools/asdlc", tree / "tools/asdlc", ignore=shutil.ignore_patterns("tests", "__pycache__"))
    shutil.copy(ROOT / "units.yaml", tree)
    (tree / "tools/asdlc/ci_local.sh").write_text("#!/usr/bin/env bash\n")
    tools = tree / "e2e/.venv/bin"
    tools.mkdir(parents=True)
    scripts = {"python": f'exec "{sys.executable}" "$@"', "uv": 'echo "${PWD#"$TREE"/} $*" >> "$UV_LOG"'}
    for name, body in scripts.items():
        (tools / name).write_text(f"#!/usr/bin/env bash\n{body}\n")
        (tools / name).chmod(0o755)
    units = subprocess.run(
        [sys.executable, str(ROOT / "tools/asdlc/units.py"), "--list", "--kind", "python"],
        capture_output=True, text=True, check=True,
    )
    for line in units.stdout.splitlines():
        (tree / line.split()[1]).mkdir(parents=True)
    identity = ["-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"]
    git = ["git", "-C", str(tree), *identity]
    subprocess.run([*git, "init", "-q"], check=True)
    subprocess.run([*git, "commit", "-q", "--allow-empty", "-m", "base"], check=True)
    subprocess.run([*git, "tag", "base"], check=True)
    (tree / changed).parent.mkdir(parents=True, exist_ok=True)
    (tree / changed).write_text("x")
    subprocess.run([*git, "add", changed], check=True)
    subprocess.run([*git, "commit", "-q", "-m", "change"], check=True)
    log = tmp_path / "uv.log"
    log.touch()
    env = {**os.environ, "BASE": "base", "TREE": str(tree.resolve()), "UV_LOG": str(log),
           "LOG_DIR": str(tmp_path / "logs"), "DOCKER_HOST": "unix:///none"}
    gate = tmp_path / "gate"
    gate.mkdir()
    shutil.copy(SCRIPTS / "gate.sh", gate)
    (gate / "buildlock.sh").write_text('#!/usr/bin/env bash\nexec "$@"\n')
    (gate / "buildlock.sh").chmod(0o755)
    result = subprocess.run([str(gate / "gate.sh"), str(tree.resolve()), "tdd"], capture_output=True, text=True, env=env, timeout=30)
    assert sorted(log.read_text().splitlines()) == synced, result.stderr


@pytest.mark.parametrize(("stamp", "generated"), [("current", False), ("older", True), (None, True)])
def test_a_worktree_never_gets_the_go_stubs_of_another_contract(tmp_path, stamp, generated):
    source, work, tools = tmp_path / "source", tmp_path / "work", tmp_path / "bin"
    tools.mkdir()
    for name, body in {"make": 'mkdir -p "$2/packages/go/gen"\necho made > "$2/packages/go/gen/stub"', "npm": "exit 0"}.items():
        (tools / name).write_text(f"#!/usr/bin/env bash\n{body}\n")
        (tools / name).chmod(0o755)
    git = ["git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-C", str(source)]
    for folder in ("contracts", "apps/buyer", "e2e/tests"):
        (source / folder).mkdir(parents=True)
        (source / folder / "file").write_text("x")
    (source / ".gitignore").write_text("gen/\nnode_modules/\n.venv\n")
    subprocess.run([*git, "init", "-q"], check=True)
    subprocess.run([*git, "add", "."], check=True)
    subprocess.run([*git, "commit", "-q", "-m", "base"], check=True)
    subprocess.run([*git, "worktree", "add", "-q", "-b", "work", str(work)], check=True)
    contract = subprocess.run([*git, "rev-parse", "HEAD:contracts"], capture_output=True, text=True, check=True).stdout.strip()
    for folder in ("e2e/.venv", "node_modules", "packages/go/gen"):
        (source / folder).mkdir(parents=True)
    (source / "packages/go/gen/stub").write_text("copied\n")
    if stamp:
        (source / "packages/go/gen/.contract").write_text((contract if stamp == "current" else "0" * 40) + "\n")
    env = {**os.environ, "SRC": str(source), "PATH": f"{tools}:{os.environ['PATH']}"}
    result = subprocess.run([str(SCRIPTS / "setup.sh"), str(work)], capture_output=True, text=True, env=env, cwd=source, timeout=30)
    assert result.returncode == 0, result.stdout + result.stderr
    assert (work / "packages/go/gen/stub").read_text() == ("made\n" if generated else "copied\n")
    assert (work / "packages/go/gen/.contract").read_text().strip() == contract


def run_e2e(tmp_path, *parts, tags="@overlay_a @overlay_b", codes=None):
    tree = tmp_path / "tree"
    (tree / "e2e/.venv/bin").mkdir(parents=True)
    (tree / "e2e/tests").mkdir()
    (tree / "e2e/tests/x.feature").write_text(f"{tags}\nFeature: x\n")
    python = tree / "e2e/.venv/bin/python"
    python.write_text(
        f'#!/bin/sh\nexec "{sys.executable}" -c \'import json, os, sys\nline = " ".join(sys.argv[1:])\n'
        'open(os.environ["CALLS"], "a").write(json.dumps(sys.argv[1:]) + "\\n")\n'
        'sys.exit(next((int(c) for m, c in json.loads(os.environ["CODES"]).items() if m in line), 0))\' "$@"\n'
    )
    python.chmod(0o755)
    calls = tmp_path / "calls"
    calls.touch()
    env = {**os.environ, "LOG_DIR": str(tmp_path / "logs"), "CALLS": str(calls), "CODES": json.dumps(codes or {})}
    out = subprocess.run([str(SCRIPTS / "e2e.sh"), str(tree), "env1", *parts], capture_output=True, text=True, env=env, timeout=30)
    ran = [json.loads(line) for line in calls.read_text().splitlines()]
    return out, [(call, call[call.index("-m") + 1]) for call in ran]


def test_the_default_e2e_parts_leave_the_operations_suite_out(tmp_path):
    out, ran = run_e2e(tmp_path)
    assert out.returncode == 0, out.stdout + out.stderr
    assert [marks for _, marks in ran] == [
        "not destructive and not ops and not needs_langfuse and not (overlay_a or overlay_b)",
        "(overlay_a or overlay_b) and not ops and not needs_langfuse",
        "destructive and not ops and not needs_langfuse and not (overlay_a or overlay_b)",
    ]
    assert "operations suite (part ops)" in out.stdout


@pytest.mark.parametrize(("code", "failed"), [(0, 0), (1, 1), (5, 1)])
def test_the_ops_part_runs_only_the_operations_suite_one_scenario_at_a_time(tmp_path, code, failed):
    out, ran = run_e2e(tmp_path, "ops", codes={"-m ops": code})
    assert out.returncode == failed, out.stdout + out.stderr
    [(call, marks)] = ran
    assert marks == "ops"
    assert "--with-overlays" in call and "-n" not in call


def test_a_default_part_without_scenarios_does_not_fail_the_run(tmp_path):
    out, ran = run_e2e(tmp_path, tags="@buyer", codes={"-m destructive and": 5})
    assert out.returncode == 0, out.stdout + out.stderr
    assert [marks for _, marks in ran] == ["not destructive and not ops and not needs_langfuse", "destructive and not ops and not needs_langfuse"]
    assert "destructive: nothing to run" in out.stdout


def test_an_unknown_e2e_part_is_refused(tmp_path):
    out, ran = run_e2e(tmp_path, "operations")
    assert (out.returncode, ran) == (2, [])
