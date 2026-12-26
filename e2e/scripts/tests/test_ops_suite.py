import re
import subprocess
import sys
from pathlib import Path

import pytest

E2E = Path(__file__).resolve().parents[2]
FEATURES = E2E / "tests/e2e/features"


def _collected(*args):
    command = [sys.executable, "-m", "pytest", "--collect-only", "-q", "-p", "no:cacheprovider"]
    out = subprocess.run([*command, *args], cwd=E2E, capture_output=True, text=True, timeout=120)
    assert out.returncode in (0, 5), out.stdout + out.stderr
    return {line for line in out.stdout.splitlines() if "::" in line}


@pytest.fixture(scope="module")
def ops():
    return _collected("tests", "-m", "ops")


def test_the_ops_marker_and_the_ops_folder_name_the_same_features():
    tagged = {
        p for p in FEATURES.rglob("*.feature") if re.search(r"(?m)^\s*@.*\bops\b", p.read_text())
    }
    assert tagged == set((FEATURES / "ops").glob("*.feature"))
    for path in tagged:
        assert re.match(r"@ops\b.*\nFeature:", path.read_text()), path


@pytest.mark.parametrize(
    "args",
    [
        (),
        ("-m", "not destructive"),
        ("-m", "admin or buyer"),
        ("-m", "buyer or not ops"),
        ("-m", "not (langfuse and ops)"),
    ],
)
def test_no_run_that_does_not_name_ops_collects_the_operations_suite(ops, args):
    assert ops
    got = _collected("tests", *args)
    assert got and not got & ops


def test_an_expression_that_needs_the_marker_selects_a_part_of_the_suite(ops):
    got = _collected("tests", "-m", "(ops) and (langfuse)")
    assert got and got < ops


def test_a_file_of_the_operations_suite_named_by_path_collects_nothing(ops):
    assert _collected(*{node.split("::")[0] for node in ops}) == set()
