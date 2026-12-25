"""The SQL of a database lives in contexts/<context>/migrations/<unit>, and no unit holds or applies a migration (ADR-0016)."""
from __future__ import annotations

import re
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "asdlc"))
import units  # noqa: E402

REAL = units.load(ROOT)
FOLDERS = {u.migrations for u in REAL.units.values() if u.migrations}
PLACES = {u.path for u in REAL.units.values()}
MIGRATION = re.compile(r"(\d{4}_\w+)\.(up|down)\.sql")
APPLIES = re.compile(r'"(github\.com/golang-migrate/migrate/\S*|github\.com/buidangphuc/agora/packages/go/pkg/(?:migrate|testkit))"|//go:embed .*\.sql\b')


def tracked(root: Path, *patterns: str) -> list[str]:
    out = subprocess.run(["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", *patterns],
                         cwd=root, check=True, capture_output=True, text=True).stdout
    return [p for p in out.split("\0") if p and (root / p).is_file()]


def folder_errors(folders: set[str], files: list[str]) -> list[str]:
    found, held = [], {}
    for path in files:
        folder, _, name = path.rpartition("/")
        held.setdefault(folder, set()).add(name)
    found += [f"{folder}: has no migration" for folder in folders - held.keys()]
    found += [f"{folder}: belongs to no unit with a database" for folder in held.keys() - folders]
    for folder, names in held.items():
        pairs: dict[str, set[str]] = {}
        for name in names:
            if match := MIGRATION.fullmatch(name):
                pairs.setdefault(match[1], set()).add(match[2])
            else:
                found.append(f"{folder}/{name}: is not a migration")
        found += [f"{folder}/{version}: has no {({'up', 'down'} - kinds).pop()} file" for version, kinds in pairs.items() if len(kinds) == 1]
    return sorted(found)


def in_a_unit(path: str) -> bool:
    return any(path.startswith(f"{place}/") for place in PLACES)


def unit_errors(files: dict[str, str]) -> list[str]:
    found = []
    for path, text in files.items():
        if not in_a_unit(path) or any(path.startswith(f"{folder}/") for folder in FOLDERS):
            continue
        if re.search(r"\.(up|down)\.sql$|/migrations/[^/]+\.sql$", path):
            found.append(f"{path}: is a migration")
        elif path.startswith(("contexts/", "edge/")) and path.endswith(".go") and not path.endswith("_test.go") and (match := APPLIES.search(text)):
            found.append(f"{path}: {match.group()}")
    return sorted(found)


def test_every_database_unit_has_its_migration_folder():
    assert FOLDERS
    assert folder_errors(FOLDERS, tracked(ROOT, ":(glob)contexts/*/migrations/**")) == []


def test_no_unit_holds_or_applies_a_migration():
    files = {p: (ROOT / p).read_text(encoding="utf-8") for p in tracked(ROOT, "*.sql", "contexts/*.go", "edge/*.go")}
    assert any(p.endswith("/cmd/server/main.go") for p in files)
    assert unit_errors(files) == []


AUDIT = "contexts/audit/migrations/audit"


@pytest.mark.parametrize("files,named", [
    ([], f"{AUDIT}: has no migration"),
    ([f"{AUDIT}/0001_init.up.sql"], f"{AUDIT}/0001_init: has no down file"),
    ([f"{AUDIT}/0001_init.down.sql"], f"{AUDIT}/0001_init: has no up file"),
    ([f"{AUDIT}/0001_init.up.sql", f"{AUDIT}/0001_init.down.sql", f"{AUDIT}/notes.txt"], f"{AUDIT}/notes.txt: is not a migration"),
    ([f"{AUDIT}/0001_init.up.sql", f"{AUDIT}/0001_init.down.sql", "contexts/audit/migrations/other/0001_init.up.sql",
      "contexts/audit/migrations/other/0001_init.down.sql"], "contexts/audit/migrations/other: belongs to no unit with a database"),
])
def test_a_wrong_migration_folder_is_named(files, named):
    assert folder_errors({AUDIT}, files) == [named]


STORE = "contexts/audit/audit/internal/store"


@pytest.mark.parametrize("path,text", [
    (f"{STORE}/migrations/0001_init.up.sql", "SELECT 1;"),
    (f"{STORE}/0001_init.down.sql", "SELECT 1;"),
    (f"{STORE}/store.go", 'import "github.com/buidangphuc/agora/packages/go/pkg/migrate"'),
    (f"{STORE}/store.go", 'import "github.com/buidangphuc/agora/packages/go/pkg/testkit"'),
    (f"{STORE}/store.go", 'import "github.com/golang-migrate/migrate/v4"'),
    (f"{STORE}/store.go", "//go:embed migrations/*.sql"),
])
def test_a_unit_that_holds_or_applies_a_migration_is_named(path, text):
    assert [line.split(": ")[0] for line in unit_errors({path: text, f"{STORE}/store_test.go": 'import "github.com/buidangphuc/agora/packages/go/pkg/migrate"'})] == [path]
