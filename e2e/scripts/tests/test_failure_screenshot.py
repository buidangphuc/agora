import os
import subprocess
import sys
from pathlib import Path

E2E = Path(__file__).resolve().parents[2]

CONFTEST = """
from pathlib import Path

import tests.conftest
from tests.conftest import *

tests.conftest.SCREENSHOT_DIR = Path(__file__).parent / "shots"
"""

FEATURE = """Feature: Scratch
  Scenario: A step fails
    Given a page is open
    When the step fails
"""

STEPS = """
from pytest_bdd import given, scenarios, when

scenarios("scratch.feature")


@given("a page is open")
def page_is_open(world):
    world.page.set_content("<h1>scratch</h1>")


@when("the step fails")
def step_fails(world):
    {before_failure}
    raise AssertionError("the original step error")
"""


def run_failing_scenario(tmp_path, before_failure="pass"):
    (tmp_path / "pytest.ini").write_text("[pytest]\n")
    (tmp_path / "conftest.py").write_text(CONFTEST)
    (tmp_path / "scratch.feature").write_text(FEATURE)
    (tmp_path / "test_scratch.py").write_text(STEPS.format(before_failure=before_failure))
    env = {k: v for k, v in os.environ.items() if not k.startswith("PYTEST_")}
    run = subprocess.run(
        [sys.executable, "-m", "pytest", "-p", "no:cacheprovider", "test_scratch.py"],
        cwd=tmp_path,
        env={**env, "PYTHONPATH": str(E2E), "HEADLESS": "true", "AGORA_ENV": "scratch"},
        capture_output=True,
        text=True,
        timeout=120,
    )
    output = run.stdout + run.stderr
    assert run.returncode == 1, output
    assert "1 failed" in output, output
    errors = [line for line in output.splitlines() if line.startswith("E  ")]
    assert errors == ["E       AssertionError: the original step error"], output
    return output


def test_a_failed_step_leaves_a_screenshot(tmp_path):
    output = run_failing_scenario(tmp_path)

    shot = tmp_path / "shots" / "A_step_fails.png"
    assert shot.is_file(), output
    assert shot.read_bytes().startswith(b"\x89PNG\r\n\x1a\n")
    assert f"Step failed: 'the step fails' -> screenshot {shot}" in output


def test_a_screenshot_that_cannot_be_saved_is_logged_and_keeps_the_step_error(tmp_path):
    output = run_failing_scenario(tmp_path, before_failure="world.page.close()")

    assert not list((tmp_path / "shots").glob("*.png"))
    assert "Step failed: 'the step fails' -> screenshot not saved: TargetClosedError" in output
