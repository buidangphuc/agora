"""Feature-manifest aggregator + validator (the auto-pipeline entry point).

Discovers the FEATURES.yaml of every unit of `units.yaml`, validates each against
`schemas/features.schema.json`, cross-checks `covered_by` pointers against the
scenarios e2e actually contains, and prints a coverage report. A manifest outside the map, a unit
without its directory, or a count under `tools/asdlc/floor.yaml` is an error. So is what would hide a
scenario from the release that has to run it (`tools/devenv/release_scenarios.py`): a scenario without
an entry, or an entry of an app that names no backend unit.

Usage:
    python scripts/features.py            # report + validation
    python scripts/features.py --strict   # exit non-zero on any error (CI gate)
    python scripts/features.py --test-levels
        # also enforce minimum test evidence per scenario kind (ASDLC-v2 plan section 8):
        # each `status: automated` entry needs the evidence its `kind:` requires, and every
        # referenced `tests:` path (relative to the polyrepo root) must exist. Opt-in; not
        # part of --strict.

Tagging scheme for any new requirement tag: `<capability>/<requirement>` (the OpenSpec
capability + requirement name), never the change id (it breaks when the change is archived).

This is the loader step the auto-generator will build on: today it validates and
reports; next it will emit .feature/steps/pages for `status: planned` entries.
"""

from __future__ import annotations

import argparse
import ast
import re
import sys
from pathlib import Path

import yaml
from jsonschema import Draft202012Validator

ROOT = Path(__file__).resolve().parent.parent
POLYREPO = ROOT.parent
sys.path[:0] = [str(POLYREPO / "tools" / "asdlc"), str(POLYREPO / "tools" / "devenv")]
import release_scenarios as release  # noqa: E402
import units  # noqa: E402

SCHEMA_PATH = ROOT / "schemas" / "features.schema.json"
FEATURES_DIR = ROOT / "tests" / "e2e" / "features"
STEPS_DIR = ROOT / "tests" / "e2e" / "step_definitions"

# kind -> evidence keys required. "e2e" = covered_by resolves; others are `tests:` keys.
KIND_REQUIRES: dict[str, tuple[str, ...]] = {
    "user_behaviour": ("e2e", "unit"),
    "contract": ("contract",),  # `buf breaking` runs separately in contracts
    "authz": ("e2e",),  # attack probe: user A touches user B's resource
    "invariant": ("unit", "property"),
    "async_event": ("integration",),  # real broker: publish + consume
    "ml_pipeline": ("integration", "leakage"),  # black-box job + leakage check
}
DEFAULT_KIND = "user_behaviour"

STATUS_ORDER = ["automated", "planned", "manual", "not-testable"]


def discover_manifests() -> list[tuple[str, Path]]:
    return [(unit.id, path) for unit, path in units.load(POLYREPO).manifests()]


def load_schema_validator() -> Draft202012Validator:
    import json

    schema = json.loads(SCHEMA_PATH.read_text(encoding="utf-8"))
    return Draft202012Validator(schema)


def scenario_exists(covered_by: str) -> bool:
    """covered_by = '<relpath>.feature::<Scenario name>' -> verify it resolves."""
    if "::" not in covered_by:
        return False
    rel, scenario = covered_by.split("::", 1)
    feature_file = FEATURES_DIR / rel
    if not feature_file.exists():
        return False
    text = feature_file.read_text(encoding="utf-8")
    names = re.findall(r"^\s*Scenario(?: Outline)?:\s*(.+?)\s*$", text, re.MULTILINE)
    return scenario.strip() in {n.strip() for n in names}


def _paths(value: object) -> list[str]:
    items = [value] if isinstance(value, str) else list(value or [])
    return [str(i).split("::", 1)[0] for i in items if i]


def test_level_errors(repo: str, feat: dict, polyrepo: Path = POLYREPO) -> list[str]:
    """Missing/dangling test evidence for one automated feature, per its `kind`."""
    if feat.get("status") != "automated":
        return []
    kind = feat.get("kind", DEFAULT_KIND)
    tests = feat.get("tests") or {}
    fid = feat.get("id")
    errs: list[str] = []
    for need in KIND_REQUIRES.get(kind, ()):
        if need == "e2e":
            if not feat.get("covered_by"):
                errs.append(f"{repo}: '{fid}' ({kind}) needs e2e evidence: covered_by")
        elif not _paths(tests.get(need)):
            errs.append(f"{repo}: '{fid}' ({kind}) needs tests.{need} evidence")
    for key, val in tests.items():
        for rel in _paths(val):
            if not (polyrepo / rel).exists():
                errs.append(f"{repo}: '{fid}' tests.{key} path not found: {rel}")
    return errs


def lower_test_errors(repo: str, feat: dict, polyrepo: Path = POLYREPO) -> list[str]:
    """Lower-level tests named by a not-testable entry that do not exist."""
    if feat.get("status") != "not-testable":
        return []
    errs: list[str] = []
    for value in (feat.get("tests") or {}).values():
        for ref in [value] if isinstance(value, str) else value:
            rel, _, name = ref.partition("::")
            path = polyrepo / rel
            if not path.is_file():
                errs.append(f"{repo}: '{feat.get('id')}' names a missing test file: {rel}")
            elif name and name not in path.read_text(encoding="utf-8"):
                errs.append(f"{repo}: '{feat.get('id')}' names a missing test: {ref}")
    return errs


def bound_scenarios(steps_dir: Path = STEPS_DIR) -> tuple[set[str], set[tuple[str, str]]]:
    """(paths bound whole by scenarios(), (path, title) pairs bound by @scenario)."""
    whole: set[str] = set()
    single: set[tuple[str, str]] = set()
    for module in sorted(steps_dir.glob("test_*.py")):
        tree = ast.parse(module.read_text(encoding="utf-8"))
        consts = {
            n.targets[0].id: n.value.value
            for n in tree.body
            if isinstance(n, ast.Assign)
            and isinstance(n.targets[0], ast.Name)
            and isinstance(n.value, ast.Constant)
        }
        for call in ast.walk(tree):
            if not isinstance(call, ast.Call) or not isinstance(call.func, ast.Name):
                continue
            args = [
                a.value if isinstance(a, ast.Constant) else consts.get(getattr(a, "id", ""))
                for a in call.args
            ]
            args = [a.split("features/", 1)[-1] if isinstance(a, str) else a for a in args]
            if call.func.id == "scenarios":
                whole.update(a for a in args if a)
            elif call.func.id == "scenario" and len(args) >= 2 and args[0] and args[1]:
                single.add((args[0], args[1]))
    return whole, single


def unbound_scenarios(features_dir: Path = FEATURES_DIR, steps_dir: Path = STEPS_DIR) -> list[str]:
    """Scenarios no test module binds: pytest never runs them."""
    whole, single = bound_scenarios(steps_dir)
    out: list[str] = []
    for path in sorted(features_dir.rglob("*.feature")):
        rel = path.relative_to(features_dir)
        if any(p.as_posix() in whole for p in (rel, *rel.parents)):
            continue
        text = path.read_text(encoding="utf-8")
        for title in re.findall(r"^\s*Scenario(?: Outline)?:\s*(.+?)\s*$", text, re.MULTILINE):
            if (rel.as_posix(), title) not in single:
                out.append(f"e2e: no test module runs {rel.as_posix()}::{title}")
    return out


def owner_errors(scenarios: dict[str, set[str]], owned: set[str]) -> list[str]:
    """Scenarios outside the operations suite that no release would run for its own sake."""
    return [
        f"e2e: no FEATURES.yaml entry covers {name}"
        for name, tags in scenarios.items()
        if "ops" not in tags and name not in owned
    ]


def backend_errors(repo: str, kind: str, feat: dict, backends: set[str]) -> list[str]:
    """An entry of an app that hides the backend its scenario needs."""
    if kind != "web" or not feat.get("covered_by"):
        return []
    named = backends & set(feat.get("services") or [])
    if feat.get("no_backend"):
        return (
            [f"{repo}: '{feat['id']}' sets no_backend but names {sorted(named)}"] if named else []
        )
    return [] if named else [f"{repo}: '{feat['id']}' names no backend unit under services"]


def left_out_errors(scenarios: dict[str, set[str]], listed: dict[str, str]) -> list[str]:
    """Lines of the list that name no scenario or give no reason."""
    where = release.LEFT_OUT.as_posix()
    return [
        (
            f"{where} names no scenario: {name}"
            if name not in scenarios
            else f"{where} gives no reason for {name}"
        )
        for name, reason in listed.items()
        if name not in scenarios or not reason
    ]


def context_counts(unit_map: units.UnitMap) -> dict[str, int]:
    """How many scenarios a release of each context or app runs."""
    services: dict[str, set[str]] = {}
    for unit in unit_map.of_kind(*units.SERVICE_KINDS):
        name = "edge" if unit.id == release.EDGE else unit_map.context(unit) or unit.id
        services.setdefault(name, set()).add(unit.id)
    scenarios = release.scenarios(unit_map.root)
    named = release.named_units(unit_map.root)
    return {
        name: sum(release.belongs(tags, named.get(s, set()), own) for s, tags in scenarios.items())
        for name, own in services.items()
    }


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--strict", action="store_true", help="exit non-zero on any error")
    parser.add_argument(
        "--test-levels",
        action="store_true",
        help="also require per-kind test evidence on automated entries (exit non-zero if missing)",
    )
    args = parser.parse_args()

    validator = load_schema_validator()
    try:
        unit_map = units.load(POLYREPO)
        manifests = discover_manifests()
        errors = units.floor_errors(unit_map)
    except units.UnitMapError as exc:
        print(f"✗ {exc}")
        return 1

    level_errors: list[str] = []
    totals: dict[str, int] = dict.fromkeys(STATUS_ORDER, 0)
    grand_total = 0
    owned: set[str] = set()
    backends = {u.id for u in unit_map.of_kind("go", "python")} - {release.EDGE}

    print(f"Feature manifests under {POLYREPO}\n")
    for repo, path in manifests:
        try:
            data = yaml.safe_load(path.read_text(encoding="utf-8"))
        except yaml.YAMLError as exc:
            errors.append(f"{repo}: YAML parse error: {exc}")
            continue

        schema_errors = sorted(validator.iter_errors(data), key=lambda e: list(e.path))
        if schema_errors:
            for e in schema_errors:
                loc = "/".join(str(p) for p in e.path) or "<root>"
                errors.append(f"{repo}: schema: {loc}: {e.message}")
            continue

        feats = data.get("features", [])
        by_status: dict[str, int] = dict.fromkeys(STATUS_ORDER, 0)
        for f in feats:
            status = f["status"]
            by_status[status] += 1
            totals[status] += 1
            grand_total += 1
            covered = f.get("covered_by")
            if status == "automated":
                if not covered:
                    errors.append(f"{repo}: '{f['id']}' is automated but has no covered_by")
                elif not scenario_exists(covered):
                    errors.append(f"{repo}: '{f['id']}' covered_by not found: {covered}")
            elif covered:
                errors.append(f"{repo}: '{f['id']}' is {status} but sets covered_by")
            if status == "automated" and covered:
                owned.add(covered)
            errors.extend(backend_errors(repo, unit_map.unit(repo).kind, f, backends))
            errors.extend(lower_test_errors(repo, f))
            if args.test_levels:
                level_errors.extend(test_level_errors(repo, f))

        summary = "  ".join(f"{s}={by_status[s]}" for s in STATUS_ORDER if by_status[s])
        print(f"  {repo:<16} {len(feats):>2} features   {summary}")

    errors.extend(unbound_scenarios())
    scenarios = release.scenarios(POLYREPO)
    errors.extend(owner_errors(scenarios, owned))
    errors.extend(left_out_errors(scenarios, release.left_out_by_name(POLYREPO)))

    autom = totals["automated"]
    coverable = grand_total - totals["not-testable"]
    pct = (autom / coverable * 100) if coverable else 0.0
    print("\nTotals:")
    for s in STATUS_ORDER:
        print(f"  {s:<13} {totals[s]}")
    print(f"  {'coverage':<13} {autom}/{coverable} automated ({pct:.0f}%)")

    print("\nScenarios per release:")
    for name, count in context_counts(unit_map).items():
        print(f"  {name:<13} {count}")

    if errors:
        print(f"\n{len(errors)} issue(s):")
        for e in errors:
            print(f"  ✗ {e}")
        if args.strict:
            return 1
    else:
        print("\nAll manifests valid; every covered_by resolves. ✓")
    if args.test_levels:
        print(f"\n--test-levels: {len(level_errors)} missing/invalid evidence item(s)")
        for e in level_errors:
            print(f"  ✗ {e}")
        if level_errors:
            return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
