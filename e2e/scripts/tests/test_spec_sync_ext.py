"""Tests for the tasks.md <-> FEATURES.yaml <-> .feature cross-check in spec_sync.py."""

import sys
import textwrap
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import spec_sync  # noqa: E402

SPEC = """# cap
#### Scenario: Buyer pays
- **WHEN** x
"""


UNITS = """contexts: {x: X}
outside: [e2e]
units:
  team-x: {path: team-x, target_path: contexts/x/x, target_id: x, kind: go, subdomain: core, cluster: chart}
  e2e: {path: e2e, target_path: e2e, target_id: e2e, kind: e2e, cluster: none}
shared: {}
inputs: {}
other: [openspec, plans, metrics]
"""


def build(tmp_path, monkeypatch, tasks, features_yaml, feature_files):
    poly = tmp_path / "poly"
    spec = poly / "openspec/changes/chg/specs/pay"
    spec.mkdir(parents=True)
    (spec / "spec.md").write_text(SPEC)
    (poly / "openspec/changes/chg/tasks.md").write_text(textwrap.dedent(tasks))
    (poly / "units.yaml").write_text(UNITS)
    (poly / "team-x").mkdir()
    (poly / "team-x/FEATURES.yaml").write_text(textwrap.dedent(features_yaml))
    fdir = poly / "e2e/tests/e2e/features"
    fdir.mkdir(parents=True)
    for name, body in feature_files.items():
        (fdir / name).write_text(body)
    monkeypatch.setattr(spec_sync, "POLYREPO", poly)
    monkeypatch.setattr(spec_sync, "OPENSPEC", poly / "openspec")
    monkeypatch.setattr(spec_sync, "FEATURES_DIR", fdir)
    issues, build.warnings = spec_sync.cross_check("chg", spec_sync.change_scenarios("chg"))
    return issues


build.warnings = []


FEAT_OK = """
repo: team-x
features:
  - {id: x.pay, title: Buyer pays, persona: buyer, entry_route: /, acceptance: [a],
     status: automated, covered_by: "pay.feature::Buyer pays"}
"""
FILE_OK = {"pay.feature": "Feature: f\n  Scenario: Buyer pays\n    Given x\n"}
TASKS_OK = "- [ ] [e2e] cover it capability: pay scenario: `Buyer pays`\n- [ ] code thing\n"


def test_clean(tmp_path, monkeypatch):
    assert build(tmp_path, monkeypatch, TASKS_OK, FEAT_OK, FILE_OK) == []


def test_unknown_capability_and_scenario(tmp_path, monkeypatch):
    t = '- [ ] [e2e] x capability: nope scenario: "Ghost"\n'
    issues = build(tmp_path, monkeypatch, t, FEAT_OK, FILE_OK)
    assert any("unknown capability 'nope'" in i for i in issues)
    assert any("unknown scenario 'Ghost'" in i for i in issues)


def test_e2e_task_without_reference(tmp_path, monkeypatch):
    issues = build(tmp_path, monkeypatch, "- [ ] [e2e] vague\n", FEAT_OK, FILE_OK)
    assert any("no capability:/scenario:" in i for i in issues)


def test_automated_without_scenario_is_contradiction(tmp_path, monkeypatch):
    issues = build(tmp_path, monkeypatch, TASKS_OK, FEAT_OK, {"pay.feature": "Feature: f\n"})
    assert any("automated but no matching .feature" in i for i in issues)


def test_planned_acceptance_without_scenario(tmp_path, monkeypatch):
    feat = FEAT_OK.replace(
        'status: automated, covered_by: "pay.feature::Buyer pays"', "status: planned"
    )
    issues = build(tmp_path, monkeypatch, TASKS_OK, feat, {})
    assert any("acceptance lines but no .feature scenario" in i for i in issues)


def test_duplicate_pinned_by_covered_by_is_warning(tmp_path, monkeypatch):
    files = dict(FILE_OK, **{"other.feature": "Feature: g\n  Scenario: Buyer pays\n"})
    issues = build(tmp_path, monkeypatch, TASKS_OK, FEAT_OK, files)
    assert issues == []
    assert any(w.startswith("duplicate scenario 'Buyer pays'") for w in build.warnings)


def test_duplicate_ambiguous_is_issue(tmp_path, monkeypatch):
    feat = FEAT_OK.replace(
        'status: automated, covered_by: "pay.feature::Buyer pays"', "status: not-testable"
    )
    files = {
        "a.feature": "Feature: f\n  Scenario: Buyer pays\n",
        "b.feature": "Feature: g\n  Scenario: Buyer pays\n",
    }
    issues = build(tmp_path, monkeypatch, TASKS_OK, feat, files)
    assert any(i.startswith("duplicate scenario 'Buyer pays'") for i in issues)


def test_untied_duplicate_is_warning(tmp_path, monkeypatch):
    files = {
        "a.feature": "Feature: f\n  Scenario: Buyer pays\n",
        "b.feature": "Feature: g\n  Scenario: Buyer pays\n",
    }
    issues = build(tmp_path, monkeypatch, TASKS_OK, "repo: team-x\nfeatures: []\n", files)
    assert issues == [] and build.warnings


def test_features_tie_is_equality_not_substring(tmp_path, monkeypatch):
    feat = FEAT_OK.replace("title: Buyer pays", "title: Buyer pays twice").replace(
        'status: automated, covered_by: "pay.feature::Buyer pays"', "status: planned"
    )
    assert build(tmp_path, monkeypatch, TASKS_OK, feat, {}) == []


def test_strict_exit_code(tmp_path, monkeypatch):
    build(tmp_path, monkeypatch, "- [ ] [e2e] vague\n", FEAT_OK, FILE_OK)
    monkeypatch.setattr(sys, "argv", ["spec_sync.py", "chg", "--strict"])
    assert spec_sync.main() == 1
    (spec_sync.OPENSPEC / "changes/chg/tasks.md").write_text(TASKS_OK)
    assert spec_sync.main() == 0


MERGED = FEAT_OK.replace('"pay.feature::Buyer pays"', '"pay.feature::Whole journey"')


def test_title_covers_when_the_merged_scenario_exists(tmp_path, monkeypatch):
    build(
        tmp_path,
        monkeypatch,
        "",
        MERGED,
        {"pay.feature": "Feature: f\n  Scenario: Whole journey\n"},
    )
    assert "Buyer pays" in spec_sync.automated_scenarios()


def test_title_does_not_cover_when_the_merged_scenario_is_missing(tmp_path, monkeypatch):
    build(tmp_path, monkeypatch, "", MERGED, {"pay.feature": "Feature: f\n  Scenario: Other\n"})
    assert "Buyer pays" not in spec_sync.automated_scenarios()


def archived_change(tmp_path, monkeypatch, title, features_yaml):
    build(tmp_path, monkeypatch, TASKS_OK, features_yaml, FILE_OK)
    spec = tmp_path / "poly/openspec/changes/archive/2026-01-01-old/specs/pay"
    spec.mkdir(parents=True)
    (spec / "spec.md").write_text(f"#### Scenario: {title}\n- **VERIFIED BY**: `t`\n")
    current = tmp_path / "poly/openspec/specs/pay/spec.md"
    current.parent.mkdir(parents=True, exist_ok=True)
    current.write_text(f"#### Scenario: {spec_sync._current_names('archive/x', title)}\n")
    monkeypatch.setattr(sys, "argv", ["spec_sync.py", "archive/2026-01-01-old", "--strict"])
    return spec_sync.main()


RENAMED = """
repo: team-x
features:
  - {id: x.a, title: "%s", persona: guest, entry_route: /, acceptance: [a], status: not-testable}
"""


def test_an_archived_scenario_with_a_former_unit_name_finds_the_renamed_entry(
    tmp_path, monkeypatch
):
    title = "Only service-team-ai reaches team-frontend-seller through TEAM_EVAL_ADDR"
    entry = RENAMED % "Only service-ai reaches seller through UPSTREAM_EVAL_ADDR"
    assert archived_change(tmp_path, monkeypatch, title, entry) == 0


def test_an_archived_scenario_without_an_entry_still_fails(tmp_path, monkeypatch):
    entry = RENAMED % "search refuses mock data"
    assert archived_change(tmp_path, monkeypatch, "team-order refuses mock data", entry) == 1


def test_an_archived_change_answers_only_for_the_scenarios_that_are_left(monkeypatch, tmp_path):
    monkeypatch.setattr(spec_sync, "OPENSPEC", tmp_path)
    delta = tmp_path / "changes/archive/2026-01-01-x/specs/cart/spec.md"
    delta.parent.mkdir(parents=True)
    delta.write_text("#### Scenario: Kept\n- **VERIFIED BY**: a\n\n#### Scenario: Replaced later\n")
    (tmp_path / "specs/cart").mkdir(parents=True)
    (tmp_path / "specs/cart/spec.md").write_text("#### Scenario: Kept\n")
    assert spec_sync.change_scenarios("archive/2026-01-01-x") == [("cart", "Kept", True)]
