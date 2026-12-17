import subprocess
from pathlib import Path

PLATFORM_CORE = Path(__file__).resolve().parents[3]


def test_platform_core_check_runs_dashboard_gate__scenario_unknown_datasource():
    result = subprocess.run(
        ["make", "-n", "-C", str(PLATFORM_CORE), "check"],
        capture_output=True,
        text=True,
        timeout=60,
    )
    assert result.returncode == 0, result.stderr
    assert "check_dashboards.py" in result.stdout


def test_dashboards_check_target_exits_zero_on_repository_files__scenario_malformed_file():
    result = subprocess.run(
        ["make", "-C", str(PLATFORM_CORE), "dashboards-check"],
        capture_output=True,
        text=True,
        timeout=60,
    )
    assert result.returncode == 0, result.stdout + result.stderr
    assert "OK" in result.stdout
