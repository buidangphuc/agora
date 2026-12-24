"""Main spec proofs and Purposes: small trees that break one thing each, and the repo job that calls the check."""
import re
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "asdlc"))
import spec_proofs  # noqa: E402

FILES = {
    "units.yaml": "contexts: {ordering: Ordering}\n"
    "outside: [apps, e2e]\n"
    "units:\n"
    "  order: {path: contexts/ordering/order, kind: go, subdomain: core, cluster: chart}\n"
    "  buyer: {path: apps/buyer, kind: web, cluster: chart}\n"
    "shared: {}\n"
    "inputs: {}\n"
    "other: []\n",
    "contexts/ordering/order/internal/rpc/order_test.go": "package rpc\n\nfunc TestCancel(t *testing.T) {\n"
    '\tt.Run("audit down", func(t *testing.T) {})\n}\n',
    "contexts/ordering/order/internal/store/store_test.go": "package store\n\nfunc TestStored(t *testing.T) {}\n",
    "apps/buyer/src/cart.test.ts": 'it("keeps the lines", () => {});\n'
    'it.each(["a", "b"])("refuses the code %s at checkout", (c) => {});\n',
    "apps/buyer/tests/test_tool.py": "class TestTool:\n    def test_runs(self):\n        pass\n",
    "apps/buyer/src/orders.test.tsx": 'describe("listOrders", () => {\n  it("maps a refusal to forbidden", () => {});\n});\n'
    'describe.each(["open", "closed"])("orders that are %s", () => {\n  it("shows the total", () => {});\n});\n',
    "apps/buyer/src/states.test.ts": 'it.each(["open orders", ["closed orders", 2]])("%s", (s) => {});\n'
    'for (const name of ["late"]) it(`${name}`, () => {});\n',
    "e2e/tests/e2e/features/order/cancel.feature": "Feature: Cancel\n\n  Scenario: A buyer cancels an order\n",
    "e2e/tests/e2e/features/order/refund.feature": "Feature: Order refund\n\n  Rule: Audit\n\n"
    "  Scenario: Order refund: a paid order is refunded\n",
}
GOOD = "`order` `internal/rpc` `TestCancel`"


@pytest.fixture
def tree(tmp_path: Path) -> Path:
    for name, text in FILES.items():
        path = tmp_path / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)
    subprocess.run(["git", "init", "-q", str(tmp_path)], check=True)
    return tmp_path


def spec(root: Path, proof: str, purpose: str = "Orders can be cancelled.", folder: str = "openspec/specs/cancel") -> Path:
    path = root / folder / "spec.md"
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(
        f"# cancel Specification\n\n## Purpose\n{purpose}\n\n## Requirements\n\n### Requirement: Cancel an order\n\n"
        "The system SHALL cancel an order.\n\n#### Scenario: Cancel\n- **WHEN** a buyer cancels\n- **THEN** it is cancelled\n"
        f"- **VERIFIED BY**: {proof}\n"
    )
    return path


def kinds(root: Path) -> list[str]:
    return [f.kind for f in spec_proofs.check(root)[0]]


@pytest.mark.parametrize(
    "proof",
    [
        GOOD,
        "`TestCancel`",
        "`order` `internal/rpc` `TestCancel/audit_down`",
        "`contexts/ordering/order/internal/rpc/order_test.go` `TestCancel`",
        "`contexts/ordering/order/internal/rpc/order_test.go::TestCancel`; `order` `internal/store` `TestStored`",
        "`apps/buyer/src/cart.test.ts` `keeps the lines`",
        "`apps/buyer/src/cart.test.ts` `refuses the code X9 at checkout`",
        "`apps/buyer/src/cart.test.ts` `refuses the code %s at checkout`",
        "`apps/buyer/tests/test_tool.py::TestTool::test_runs`",
        "apps/buyer/tests/test_tool.py",
        'e2e `features/order/cancel.feature` "A buyer cancels an order"',
        "`apps/buyer/src/orders.test.tsx` `maps a refusal to forbidden`",
        "`apps/buyer/src/orders.test.tsx` `listOrders › maps a refusal to forbidden`",
        "`apps/buyer/src/orders.test.tsx` `listOrders maps a refusal to forbidden`",
        "`apps/buyer/src/orders.test.tsx` `orders that are open › shows the total`",
        "`apps/buyer/src/orders.test.tsx` `listOrders`",
        "`apps/buyer/src/states.test.ts` `closed orders`",
        "e2e `features/order/refund.feature` `Order refund: a paid order is refunded`",
        "e2e `features/order/refund.feature` `Audit: Order refund: a paid order is refunded`",
        f'{GOOD}; e2e scenario "A buyer cancels an order"',
        f'{GOOD} (the "order is gone" answer is a manual check)',
    ],
)
def test_a_proof_that_exists_passes(tree: Path, proof: str) -> None:
    spec(tree, proof)
    assert spec_proofs.check(tree) == ([], [], 1)


@pytest.mark.parametrize(
    ("proof", "kind"),
    [
        ("`order` `internal/rpc` `TestCancelled`", "missing"),
        ("`order` `internal/rpc` `TestCancel/audit_slow`", "missing"),
        ("`order` `internal/handler` `TestCancel`", "elsewhere"),
        ("`contexts/ordering/order/internal/store/store_test.go` `TestCancel`", "elsewhere"),
        ("`contexts/ordering/order/internal/rpc/gone_test.go`", "missing-file"),
        ('e2e `features/order/cancel.feature` "A seller cancels an order"', "missing"),
        ("`apps/buyer/src/cart.test.ts` `drops the lines`", "missing"),
        ("`apps/buyer/src/cart.test.ts` `accepts the code X9 at checkout`", "missing"),
        ("e2e `features/order/refund.feature` `Order refund: audit unavailable is refused`", "missing"),
        ("e2e `features/order/refund.feature` `Audit: the refund is recorded`", "missing"),
        ("`apps/buyer/src/orders.test.tsx` `listOrders maps a timeout to unavailable`", "missing"),
        ("`apps/buyer/src/orders.test.tsx` `orders that are open › shows the date`", "missing"),
        ("`apps/buyer/src/states.test.ts` `this title was renamed`", "missing"),
        ("`apps/buyer/src/states.test.ts` `listOrders › this title was renamed`", "missing"),
        (f'{GOOD}; `order` `internal/rpc` "a pending order is invisible"', "missing"),
        (f'{GOOD}; integration test "a pending order is invisible"', "missing"),
        (f'{GOOD}; e2e "a pending order is invisible"', "missing"),
        (f'{GOOD}; e2e scenario "a pending order is invisible"', "missing"),
        ("", "empty"),
    ],
)
def test_a_stale_proof_is_found(tree: Path, proof: str, kind: str) -> None:
    spec(tree, proof)
    assert kinds(tree) == [kind]


def test_one_dead_name_next_to_a_good_one_is_found(tree: Path) -> None:
    spec(tree, f'{GOOD}; e2e `features/order/cancel.feature` "A seller cancels an order"')
    assert kinds(tree) == ["missing"]


def test_a_renamed_go_test_is_found(tree: Path) -> None:
    spec(tree, GOOD)
    path = tree / "contexts/ordering/order/internal/rpc/order_test.go"
    path.write_text(path.read_text().replace("TestCancel", "TestCancelOrder"))
    assert kinds(tree) == ["missing"]


def test_a_line_with_no_name_is_listed_and_does_not_fail(tree: Path) -> None:
    spec(tree, "`make contract-lint` (tasks 1.4)")
    findings, unnamed, total = spec_proofs.check(tree)
    assert findings == []
    assert [(cap, line) for cap, _, line in unnamed] == [("cancel", "`make contract-lint` (tasks 1.4)")]
    assert total == 1


@pytest.mark.parametrize("purpose", ["TBD - created by archiving change cancel. Update Purpose after archive.", ""])
def test_a_placeholder_purpose_is_found(tree: Path, purpose: str) -> None:
    spec(tree, GOOD, purpose)
    assert kinds(tree) == ["purpose"]


@pytest.mark.parametrize("operation", ["MODIFIED", "REMOVED"])
def test_a_requirement_that_an_open_change_replaces_is_pending(tree: Path, operation: str) -> None:
    spec(tree, "`TestGone`")
    delta = tree / "openspec/changes/drop-cancel/specs/cancel/spec.md"
    delta.parent.mkdir(parents=True)
    delta.write_text(f"## {operation} Requirements\n\n### Requirement: Cancel an order\n")
    assert [f.pending for f in spec_proofs.check(tree)[0]] == ["drop-cancel"]
    assert spec_proofs.main(["--root", str(tree)]) == 0


@pytest.mark.parametrize(
    ("change", "text"),
    [
        ("drop-cancel", "## MODIFIED Requirements\n\n### Requirement: Another one\n"),
        ("drop-cancel", "## ADDED Requirements\n\n### Requirement: Cancel an order\n"),
        ("archive/2026-01-01-drop-cancel", "## MODIFIED Requirements\n\n### Requirement: Cancel an order\n"),
    ],
)
def test_other_changes_do_not_excuse_a_stale_proof(tree: Path, change: str, text: str) -> None:
    spec(tree, "`TestGone`")
    delta = tree / "openspec/changes" / change / "specs/cancel/spec.md"
    delta.parent.mkdir(parents=True)
    delta.write_text(text)
    assert spec_proofs.main(["--root", str(tree)]) == 1


def test_the_report_says_how_to_fix_each_kind(tree: Path, capsys: pytest.CaptureFixture[str]) -> None:
    spec(tree, "`TestGone`", "TBD - created by archiving change cancel. Update Purpose after archive.")
    assert spec_proofs.main(["--root", str(tree)]) == 1
    out = capsys.readouterr().out
    assert "missing: openspec/specs/cancel/spec.md:15: TestGone" in out
    assert "in the same PR" in out
    assert "HOW TO FIX purpose" in out


def test_the_repo_job_runs_the_check() -> None:
    text = (ROOT / "tools/asdlc/ci_local.sh").read_text()
    job = re.search(r"^job_repo\(\) \{\n(.*?)^\}", text, re.M | re.S)
    assert job and "tools/asdlc/spec_proofs.py" in job[1]


def test_the_real_specs_pass() -> None:
    findings = [str(f) for f in spec_proofs.check(ROOT)[0] if not f.pending]
    assert findings == []
