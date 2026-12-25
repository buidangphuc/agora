#!/usr/bin/env python3
"""The SQL of new migrations (contexts/<context>/migrations/<unit>), against a base commit.

Usage: sql_check.py --base REF
A file that REF does not hold at the same path is checked in full; a file that moves in from another folder counts as new.
A file that REF holds must stay as it is. Output: `path: reason` per finding on stderr, exit 1 when there is one.
"""
from __future__ import annotations

import argparse
import re
import subprocess
import sys
from pathlib import Path

FILES = ":(glob)contexts/*/migrations/**/*.sql"
NAME = re.compile(r"(\d+)_.+\.(up|down)\.sql")
TOKEN = re.compile(
    r"--[^\n]*|/\*.*?\*/"
    r"|(?<![\w$])\$(?P<tag>(?:[A-Za-z_]\w*)?)\$(?P<body>.*?)\$(?P=tag)\$"
    r"|(?<!\w)[eE]'(?P<escaped>(?:[^'\\]|\\.|'')*)'"
    r"|'(?P<text>(?:[^']|'')*)'"
    r'|"(?:[^"]|"")*"',
    re.S,
)
START = r"(?:^|[()]|\b(?:BEGIN(?: ATOMIC)?|THEN|ELSE|LOOP)\b) ?"
RULES = [(name, re.compile(pattern, re.I)) for name, pattern in (
    ("changes rights", rf"{START}(?:GRANT|REVOKE|ALTER DEFAULT PRIVILEGES)\b|{START}CREATE SCHEMA\b.*\bGRANT\b"),
    ("handles roles", rf"{START}(?:(?:CREATE|ALTER|DROP) (?:ROLE|USER|GROUP)|SET (?:(?:LOCAL|SESSION) )?ROLE|SET (?:(?:LOCAL|SESSION) )?SESSION AUTHORIZATION"
                      r"|RESET (?:ROLE|SESSION AUTHORIZATION)|(?:REASSIGN|DROP) OWNED)\b|\bOWNER TO\b"),
    ("handles extensions", rf"{START}(?:CREATE|ALTER|DROP) EXTENSION\b"),
    ("uses SECURITY DEFINER", r"\bSECURITY DEFINER\b"),
    ("uses COPY ... PROGRAM", rf"{START}COPY\b.*\bPROGRAM\b"),
    ("cannot run in one transaction", rf"{START}(?:COMMIT|ROLLBACK|ABORT|VACUUM|ALTER SYSTEM|(?:CREATE|DROP) (?:DATABASE|TABLESPACE))\b"
                                      r"|^(?!REFRESH\b).*\bCONCURRENTLY\b"),
)]
TOP_LEVEL = re.compile(r"^(?:BEGIN|START TRANSACTION|END|SAVEPOINT|RELEASE|PREPARE TRANSACTION)\b", re.I)
WRITE = re.compile(rf"{START}(?:UPDATE|DELETE FROM)\b", re.I)


def statements(sql: str, top: bool = True):
    inner = []

    def plain(token: re.Match) -> str:
        text = token.group()
        if token["body"] is not None:
            inner.append(token["body"])
            return "''"
        content = token["escaped"] if token["escaped"] is not None else token["text"]
        if content is not None:
            if not top or re.search(r"\b(?:DO|AS)\s*$", sql[:token.start()], re.I):
                inner.append(content.replace("''", "'"))
            return "''"
        return '"name"' if text.startswith('"') else " "

    for statement in TOKEN.sub(plain, sql).split(";"):
        if flat := " ".join(statement.split()):
            yield flat, top
    for body in inner:
        yield from statements(body, False)


def writes_every_row(statement: str) -> bool:
    for found in WRITE.finditer(statement):
        rest, before = statement[found.end():], None
        while rest != before:
            rest, before = re.sub(r"\([^()]*\)", " ", rest), rest
        if not re.search(r"\bWHERE\b", rest.split(")")[0], re.I):
            return True
    return False


def broken_rules(sql: str) -> list[str]:
    broken = []
    for statement, top in statements(sql):
        broken += [name for name, pattern in RULES if pattern.search(statement)]
        if top and TOP_LEVEL.search(statement):
            broken.append("cannot run in one transaction")
        if writes_every_row(statement):
            broken.append("updates or deletes without WHERE")
    return list(dict.fromkeys(broken))


def git(root: Path, *args: str) -> list[str]:
    done = subprocess.run(["git", *args], cwd=root, capture_output=True, text=True)
    if done.returncode != 0:
        sys.exit(f"sql_check: git {args[0]} failed: {done.stderr.strip()}")
    return [line for line in done.stdout.split("\0") if line]


def version(path: str) -> int | None:
    name = NAME.fullmatch(Path(path).name)
    return int(name[1]) if name else None


def findings(root: Path, base: str) -> list[str]:
    merged = {p for p in git(root, "ls-tree", "-r", "-z", "--name-only", base, "contexts/") if re.fullmatch(r"contexts/[^/]+/migrations/.+\.sql", p)}
    present = {p for p in git(root, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", FILES) if (root / p).is_file()}
    touched = set(git(root, "diff", "--no-renames", "--name-only", "-z", base, "--", FILES))
    newest: dict[str, int] = {}
    for path in merged:
        folder = path.rpartition("/")[0]
        newest[folder] = max(newest.get(folder, -1), version(path) or 0)
    found = [f"{p}: was edited, renamed or deleted after it was merged; add a new migration" for p in merged if p in touched or p not in present]
    for path in present - merged:
        number, last = version(path), newest.get(path.rpartition("/")[0], -1)
        if number is None:
            found.append(f"{path}: is not named <number>_<name>.up.sql or .down.sql")
        elif number <= last:
            found.append(f"{path}: has a number that is not higher than {last}, the newest merged one")
        found += [f"{path}: {rule}" for rule in broken_rules((root / path).read_text(encoding="utf-8"))]
    return sorted(found)


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--base", required=True)
    base = ap.parse_args().base
    root = Path(git(Path.cwd(), "rev-parse", "--show-toplevel")[0].strip())
    found = findings(root, base)
    for line in found:
        print(f"ERROR: {line}", file=sys.stderr)
    if not found:
        print("sql_check: OK")
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main())
