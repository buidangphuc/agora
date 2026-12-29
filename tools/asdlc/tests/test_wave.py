from __future__ import annotations

import json
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
WORKFLOW = ROOT / ".claude/skills/wave-build/wave.js"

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
