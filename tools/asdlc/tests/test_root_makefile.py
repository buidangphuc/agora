from __future__ import annotations

import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "asdlc"))
import units  # noqa: E402

UNIT_TARGETS = ("build", "run", "test", "lint", "check-env", "check", "migrate", "docker")


def make(*args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(["make", "-C", str(ROOT), *args], capture_output=True, text=True, timeout=60)


def go_units() -> list[str]:
    return [unit.path for unit in units.load(ROOT).of_kind("go")]


@pytest.mark.parametrize("target", UNIT_TARGETS)
def test_a_unit_target_refuses_a_missing_or_unknown_unit(target: str) -> None:
    missing = make(target)
    assert missing.returncode != 0
    assert "UNIT=" in missing.stderr
    unknown = make(target, "UNIT=no-such-unit")
    assert unknown.returncode != 0
    assert "no-such-unit" in unknown.stderr


def test_every_go_unit_runs_the_full_gate_from_the_root() -> None:
    paths = go_units()
    assert len(paths) > 10
    for unit in paths:
        plan = make("-n", "check", f"UNIT={unit}")
        assert plan.returncode == 0, plan.stderr
        assert f"cd {unit} && go vet ./..." in plan.stdout
        assert "packages/go/.golangci.yml" in plan.stdout
        assert "GO_SDK_REQUIRE_DOCKER=1" in plan.stdout
        assert "go test -race ./..." in plan.stdout
        assert "TestEnvExampleInSync" in plan.stdout


def test_the_default_binary_of_every_go_unit_exists() -> None:
    for unit in go_units():
        plan = make("-n", "run", f"UNIT={unit}")
        assert plan.returncode == 0, plan.stderr
        binary = plan.stdout.split("./cmd/")[1].split()[0]
        assert (ROOT / unit / "cmd" / binary / "main.go").is_file(), f"{unit}: {binary}"


def test_migrate_runs_the_runner_on_the_folder_of_the_unit() -> None:
    for unit in units.load(ROOT).of_kind("go"):
        plan = make("-n", "migrate", f"UNIT={unit.path}")
        assert plan.returncode == 0, plan.stderr
        if unit.migrations:
            assert plan.stdout.splitlines()[-1] == f"go run ./packages/go/cmd/migrate {unit.migrations}"
    refused = make("migrate", "UNIT=edge/gateway")
    assert refused.returncode != 0
    assert "edge/migrations/gateway" in refused.stderr


def test_no_go_unit_holds_its_own_make_or_lint_file() -> None:
    copies = [
        str(path.relative_to(ROOT))
        for unit in [*go_units(), "contracts"]
        for name in ("Makefile", "make", "go-service.mk", ".golangci.yml")
        if (path := ROOT / unit / name).exists()
    ]
    assert copies == []


def test_the_contract_gate_lints_compares_and_checks_dashboards() -> None:
    plan = make("-n", "contract-check")
    assert plan.returncode == 0, plan.stderr
    for step in ("buf lint", "buf breaking", "check_dashboards.py"):
        assert step in plan.stdout


def test_the_go_code_of_every_unit_comes_from_the_one_template() -> None:
    plan = make("-n", "proto")
    assert plan.returncode == 0, plan.stderr
    assert plan.stdout.splitlines() == ["cd contracts && buf generate"]
