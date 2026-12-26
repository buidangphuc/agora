import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools/devenv"))
import release_scenarios as rs  # noqa: E402

KINDS = {"order": "go", "payment": "go", "eval": "go", "buyer": "web", "gateway": "go", "contracts": "contract"}
SHOP = """@shop
Feature: Shop

  @smoke
  Scenario: Home opens
    Given a step

  Scenario: Order is placed
    Given a step

  Scenario Outline: Order is paid
    Given a step
    Then it is <how>

    Examples:
      | how  |
      | cash |
      | card |

  Scenario: Vote is stored
    Given a step

  Scenario: Mail arrives
    Given a step
"""
OPS = "@ops\nFeature: Ops\n  Scenario: Order service stops\n    Given a step\n"
STEPS = """import pytest
from pytest_bdd import given, scenario, scenarios, then


@given("a step")
def a_step():
    pass


@then("it is cash")
@then("it is card")
def paid():
    pass


@scenario("shop.feature", "Order is placed")
def test_named():
    pass


scenarios("shop.feature", "ops/stop.feature")
"""


def entry(name, services, scenario, status="automated"):
    return {"id": name, "services": services, "status": status, **({"covered_by": scenario} if scenario else {})}


@pytest.fixture
def tree(tmp_path):
    units = {name: {"path": name, "kind": kind} for name, kind in KINDS.items()}
    (tmp_path / "units.yaml").write_text(yaml.safe_dump({"units": units}))
    features = {
        "order": [entry("order.placed", ["order", "gateway"], "shop.feature::Order is placed"), entry("order.idea", ["payment"], None, "planned")],
        "payment": [entry("payment.stop", ["order"], "ops/stop.feature::Order service stops")],
        "buyer": [
            entry("buyer.home", ["buyer"], "shop.feature::Home opens"),
            entry("buyer.paid", ["buyer", "order", "payment", "postgres"], "shop.feature::Order is paid"),
            entry("buyer.vote", ["buyer", "eval", "order"], "shop.feature::Vote is stored"),
            entry("buyer.mail", ["buyer", "payment"], "shop.feature::Mail arrives"),
        ],
    }
    for unit, entries in features.items():
        (tmp_path / unit).mkdir()
        (tmp_path / unit / "FEATURES.yaml").write_text(yaml.safe_dump({"features": entries}))
    folder = tmp_path / rs.FEATURES
    (folder / "ops").mkdir(parents=True)
    (folder / "shop.feature").write_text(SHOP)
    (folder / "ops/stop.feature").write_text(OPS)
    (tmp_path / rs.LEFT_OUT).write_text('"shop.feature::Mail arrives": the mail is read with docker\n')
    (tmp_path / "e2e/tests/test_shop.py").write_text(STEPS)
    (tmp_path / "e2e/pytest.ini").write_text("[pytest]\nbdd_features_base_dir = tests/e2e/features\nmarkers =\n  shop\n  smoke\n  ops\n")
    return tmp_path


ALL = {"order", "payment", "buyer", "gateway"}


def titles(scenarios):
    return {s.partition("::")[2] for s in scenarios}


def test_a_scenario_belongs_to_the_units_that_own_it_or_that_it_names(tree):
    assert titles(rs.select(tree, ["order"], ALL)[0]) == {"Home opens", "Order is placed", "Order is paid"}
    assert titles(rs.select(tree, ["payment"], ALL)[0]) == {"Home opens", "Order is paid"}


def test_the_gateway_runs_everything_but_the_operations_suite(tree):
    chosen, left_out = rs.select(tree, ["gateway"], ALL)
    assert titles(chosen) == {"Home opens", "Order is placed", "Order is paid"}
    assert titles(left_out) == {"Vote is stored", "Mail arrives"}


def test_a_scenario_is_left_out_with_its_reason(tree):
    left_out = rs.select(tree, ["order", "payment"], ALL)[1]
    assert left_out == {
        "shop.feature::Mail arrives": "the mail is read with docker",
        "shop.feature::Vote is stored": "eval does not run there",
    }
    assert "shop.feature::Mail arrives" not in rs.select(tree, ["order"], ALL)[1]
    assert rs.select(tree, ["order"], {"order", "buyer"})[1]["shop.feature::Order is paid"] == "payment does not run there"


def test_a_tree_without_the_list_leaves_nothing_out_by_name(tree):
    (tree / rs.LEFT_OUT).unlink()
    assert "Mail arrives" in titles(rs.select(tree, ["payment"], ALL)[0])


def test_a_service_that_is_no_unit_is_refused(tree):
    with pytest.raises(ValueError, match="ordr"):
        rs.select(tree, ["ordr"], ALL)


def run(tree, *args):
    command = [sys.executable, "-m", "pytest", "-q", "-rA", "-p", "release_scenarios", "-p", "no:cacheprovider", f"--release-root={tree}", *args]
    return subprocess.run(command, cwd=tree / "e2e", env={"PYTHONPATH": str(ROOT / "tools/devenv")}, capture_output=True, text=True, timeout=120)


@pytest.mark.parametrize("workers", ["0", "2"])
def test_pytest_runs_the_scenarios_of_the_release_and_names_the_others(tree, workers):
    out = run(tree, "--release", "payment", "--running", ",".join(ALL), "-n", workers)
    assert out.returncode == 0, out.stdout + out.stderr
    passed = {line.split("::")[1] for line in out.stdout.splitlines() if line.startswith("PASSED")}
    assert passed == {"test_home_opens", "test_order_is_paid[cash]", "test_order_is_paid[card]"}
    assert "release of payment: 2 scenarios, 1 left out" in out.stdout
    assert out.stdout.count("left out: shop.feature::Mail arrives: the mail is read with docker") == 1


def test_pytest_fails_when_nothing_is_chosen(tree):
    out = run(tree, "--release", "payment", "--running", "gateway")
    assert out.returncode == pytest.ExitCode.USAGE_ERROR, out.stdout + out.stderr
    assert "no scenario belongs to the release of payment" in out.stdout + out.stderr


def test_pytest_without_a_release_runs_everything(tree):
    out = run(tree)
    assert out.returncode == 0 and "7 passed" in out.stdout, out.stdout + out.stderr


def test_a_file_of_the_list_exists_for_the_real_tree_and_its_smoke_runs_without_modelserve():
    units = yaml.safe_load((ROOT / "units.yaml").read_text())["units"]
    running = {name for name, unit in units.items() if unit.get("cluster") == "chart"} | {"analytics"}
    chosen, left_out = rs.select(ROOT, ["gateway"], running)
    assert {s for s, tags in rs.scenarios(ROOT).items() if "smoke" in tags} <= set(chosen)
    assert {reason for reason in left_out.values() if "run there" in reason} == {"eval does not run there", "modelserve does not run there"}
    assert set(yaml.safe_load((ROOT / rs.LEFT_OUT).read_text())) <= set(left_out)
