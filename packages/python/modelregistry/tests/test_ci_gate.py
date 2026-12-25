"""The local gate runs this library's checks (spec: model-registry, scenarios of "The gate runs the library checks")."""
import re
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[4]
LIBRARY = Path(__file__).resolve().parents[1].relative_to(ROOT).as_posix()
GATE = (ROOT / "tools/asdlc/ci_local.sh").read_text(encoding="utf-8")


def _checks() -> list[str]:
    case = re.search(r"(?ms)^    modelregistry\)\n(.*?);;$", GATE)
    assert case, "ci_local.sh has no check of the unit modelregistry"
    return [line.strip() for line in case[1].splitlines() if line.strip()]


def test_a_library_change_selects_the_library_check():
    """Scenario: A library change runs the library check."""
    unit_path = ROOT / "tools/asdlc/unit_path.sh"
    out = subprocess.run(["bash", str(unit_path), "modelregistry"], capture_output=True, text=True, check=True).stdout
    assert out.strip() == LIBRARY
    assert re.search(r"(?m)^\s*if shared_selected modelregistry\b.*; then check_unit check_python modelregistry\b", GATE)
    assert re.search(r"(?m)^\[ \$\{#JOBS\[@\]\} -eq 0 \] && JOBS=\(.*\bpython\b.*\)$", GATE), "python is not a default job"


def test_the_check_runs_lint_types_and_tests_and_swallows_no_failure():
    """Scenario: A failing test fails the gate."""
    assert _checks() == ["py_env 3.10 --all-extras", "ruff check .", "mypy src", "pytest -q"]
