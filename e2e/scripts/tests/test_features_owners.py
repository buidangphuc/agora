"""Tests for the rules that let a release choose its scenarios (features.py --strict)."""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import features  # noqa: E402

BACKENDS = {"order"}


def entry(**kw):
    return {"id": "a.b", "status": "automated", "covered_by": "x.feature::S", **kw}


def test_a_scenario_outside_the_operations_suite_needs_an_owner():
    scenarios = {"x.feature::S": {"buyer"}, "x.feature::T": {"smoke"}, "ops/y.feature::U": {"ops"}}
    assert features.owner_errors(scenarios, {"x.feature::S"}) == [
        "e2e: no FEATURES.yaml entry covers x.feature::T"
    ]


def test_an_entry_of_an_app_names_a_backend_besides_the_gateway():
    def errs(**kw):
        return features.backend_errors("buyer", "web", entry(**kw), BACKENDS)

    assert errs(services=["buyer", "order"]) == []
    for services in (["buyer"], ["buyer", "gateway"], ["buyer", "postgres"]):
        assert "names no backend unit" in errs(services=services)[0]
    assert "names no backend unit" in errs()[0]
    assert errs(services=["buyer"], no_backend=True) == []
    assert "sets no_backend" in errs(services=["buyer", "order"], no_backend=True)[0]
    assert errs(services=["buyer"], status="planned", covered_by=None) == []


def test_an_entry_of_a_backend_needs_no_other_backend():
    assert features.backend_errors("gateway", "go", entry(services=["gateway"]), BACKENDS) == []


def test_a_line_of_the_list_names_a_scenario_and_a_reason():
    scenarios = {"x.feature::S": set(), "x.feature::T": set()}
    listed = {
        "x.feature::S": "reads the mail with SQL",
        "x.feature::Gone": "why",
        "x.feature::T": None,
    }
    assert features.left_out_errors(scenarios, listed) == [
        "e2e/not-on-the-cluster.yaml names no scenario: x.feature::Gone",
        "e2e/not-on-the-cluster.yaml gives no reason for x.feature::T",
    ]


def test_the_counts_name_every_context_and_app():
    counts = features.context_counts(features.units.load(features.POLYREPO))
    assert set(counts) >= {"identity", "payment", "ai", "buyer", "seller", "admin", "edge"}
    assert counts["edge"] == max(counts.values())
    assert min(counts.values()) > 0


def test_a_release_of_order_runs_every_order_and_payment_scenario():
    named = features.release.named_units(features.POLYREPO)
    flows = [
        name
        for name in features.release.scenarios(features.POLYREPO)
        if name.startswith(("order/", "payment/"))
    ]
    assert flows and [name for name in flows if "order" not in named[name]] == []
