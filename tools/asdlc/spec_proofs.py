#!/usr/bin/env python3
"""Every main spec has a Purpose, and every proof its VERIFIED BY lines name exists at the place given.

Usage: spec_proofs.py [--root DIR] [--specs DIR] [--cap CAPABILITY] [--unnamed]

A proof is a test function, a test title, a .feature scenario or a file. A name is looked up in the file before it on the
line, else in the unit and package before it (units come from units.yaml), else in the whole tree.
--specs reads other specs, such as the deltas of a change; --unnamed lists the lines that name no test (a command, a manual check).
A requirement that an open change modifies or removes is reported as pending and does not fail: the archive replaces it.
Exit 1 on a finding.
"""
from __future__ import annotations

import argparse
import re
import subprocess
import sys
from collections import Counter, defaultdict
from dataclasses import dataclass
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import units  # noqa: E402

PLACEHOLDER = "TBD - created by archiving"
MARK = "**VERIFIED BY**"
HINTS = {
    "missing": "no test or scenario has this name. After a rename or a deletion, change the proof line in the same PR: name the "
    "test that proves the scenario now, or remove the scenario with an OpenSpec change when the behaviour is gone.",
    "elsewhere": "the name exists in another place. Correct the path on the proof line.",
    "missing-file": "the file does not exist. Correct the path, or name the test that proves the scenario now.",
    "empty": "the line names nothing. Name the test, or the command or manual check when no test can prove the scenario.",
    "purpose": "the spec has no real Purpose. Write one sentence that says what the capability does, from its requirements.",
}
EXT = r"(?:go|py|tsx?|mjs|js|feature|sh)"
SEGMENT = r"(?:[\w@.+-]|\([\w-]+\)|\[[.\w-]+\])+"
IDENT = re.compile(r"^(?:Test[A-Z_0-9]\w*|Benchmark[A-Z]\w*|Fuzz[A-Z]\w*|test_\w+)(?:/.*|::.*|\[.*)?$")
FILE = re.compile(rf"^((?:[\w@.+\- ]|\([\w-]+\)|\[[.\w-]+\]|/)+\.{EXT})(?:\s*(?:::|›|#|>)\s*(.+))?$")
TOKEN = re.compile(rf"`([^`]+)`|\"([^\"]+)\"|“([^”]+)”|({SEGMENT}(?:/{SEGMENT})*(?:::[\w:.\-\[\]]+)?)")
BARE_TITLE = re.compile(r"(?<!`)([\w./\-\[\]()]+\.(?:feature|tsx?))(?:::| › )([^`;\"]+?)(?=\. |\.?$|;| \()")
FILLER = r"(?:scenarios?|checks?|subtests?|feature|cases?|tests?)"
GAP = re.compile(rf"[\s,;+&/›>:`-]*(?:and\s+|unit\s+)?{FILLER}?[\s:]*(?:and\s+)?")
AFTER_TEST_WORD = re.compile(r"\b(?:e2e|tests?|scenarios?)[\s:`]*$")
COMMAND = re.compile(r"(?:make|npm|npx|go|python3?|pytest|openspec|buf|helm|git|docker)\s")
PACKAGE = re.compile(r"(internal|cmd|pkg)(/[\w.-]+)*")
STRING = r"""(?:'((?:\\.|[^'\\\n])*)'|"((?:\\.|[^"\\\n])*)"|`((?:\\.|[^`\\])*)`)"""
JS_CALL = re.compile(r"\b(it|test|describe|specify)((?:\.(?!each)\w+)*)\s*\(\s*" + STRING)
JS_EACH = re.compile(r"\b(it|test|describe|specify)((?:\.(?!each)\w+)*)\.each\b")
JS_EACH_TITLE = re.compile(r"[)`]\s*\(\s*" + STRING + r"\s*,")
JS_STRING = re.compile(STRING)
MIN_LITERAL = 8
JS_TEST = re.compile(r"\.(test|spec)\.|/tests?/|/e2e/")
VARIABLE = re.compile(r"\$\{[^}]*\}|\$[\w.]+|%[sdifjoOp#]")
CLOSING = re.compile(r"^#{1,3} ", re.M)


@dataclass(frozen=True)
class Finding:
    kind: str
    cap: str
    line: int
    proof: str
    where: tuple[str, ...] = ()
    pending: str = ""

    def __str__(self) -> str:
        seen = f" (found in {', '.join(self.where[:3])})" if self.where else ""
        return f"{self.kind}: openspec/specs/{self.cap}/spec.md:{self.line}: {self.proof}{seen}"


def _norm(text: str) -> str:
    return re.sub(r"[\W_]+", " ", text.lower()).strip()


class Tree:
    """The tests, scenarios and files of a checkout."""

    def __init__(self, root: Path):
        listed = subprocess.run(
            ["git", "-C", str(root), "ls-files", "-co", "--exclude-standard"], capture_output=True, text=True, check=True
        ).stdout.splitlines()
        self.files = {f for f in listed if (root / f).is_file()}
        self.dirs = {p.as_posix() for f in self.files for p in Path(f).parents}
        self.named: dict[str, set[str]] = defaultdict(set)
        self.titles: dict[str, list[tuple[str, re.Pattern | None]]] = defaultdict(list)
        self.containers: dict[str, list[tuple[str, re.Pattern | None]]] = defaultdict(list)
        self.text: dict[str, str] = {}
        self.by_base: dict[str, list[str]] = defaultdict(list)
        unit_map = units.load(root)
        self.unit_dirs = {s.id: s.path for s in unit_map.shared.values()}
        self.unit_dirs |= {name: u.path for u in unit_map.units.values() for name in (u.id, u.final_id)}
        for path in sorted(self.files):
            self._read(root, path)

    def _read(self, root: Path, path: str) -> None:
        if not re.search(rf"\.{EXT}$", path) or (path.endswith(".go") and not path.endswith("_test.go")):
            return
        try:
            text = (root / path).read_text("utf-8")
        except UnicodeDecodeError:
            return
        self.text[path] = text
        self.by_base[Path(path).name].append(path)
        if path.endswith(".go"):
            for name in re.findall(r"^func ((?:Test|Benchmark|Fuzz)\w*)\(", text, re.M):
                self.named[name].add(path)
            for title in re.findall(r'"([^"\\\n]{8,})"', text):
                self.titles[path].append((_norm(title), None))
            for name in re.findall(r'\bt\.Run\("(Test[A-Z]\w+)', text):
                self.named[name].add(path)
        elif path.endswith(".py"):
            for name in re.findall(r"^\s*(?:(?:async )?def (test\w*)\(|class (Test\w*))", text, re.M):
                self.named["".join(name)].add(path)
                self.titles[path].append((_norm("".join(name).removeprefix("test")), None))
        elif path.endswith(".feature"):
            for keyword, title in re.findall(r"^\s*(Scenario(?: Outline)?|Feature|Rule):\s*(.+?)\s*$", text, re.M):
                self._title(path, title, keyword in ("Feature", "Rule"))
        elif JS_TEST.search(path):
            self._read_js(path, text)

    def _read_js(self, path: str, text: str) -> None:
        for word, chain, *title in JS_CALL.findall(text):
            self._title(path, "".join(title), "describe" in word + chain)
        for each in JS_EACH.finditer(text):
            title = JS_EACH_TITLE.search(text, each.end())
            if not title:
                continue
            container = "describe" in each[1] + each[2]
            self._title(path, "".join(filter(None, title.groups())), container)
            for value in JS_STRING.findall(text[each.end():title.start()]):
                if len(_norm("".join(value))) >= MIN_LITERAL:
                    self._title(path, "".join(value), container)

    def _title(self, path: str, title: str, container: bool = False) -> None:
        title = re.sub(r"\\(.)", r"\1", title)
        parts = VARIABLE.split(title)
        pattern = None
        if len(parts) > 1 and sum(len(_norm(p)) for p in parts) >= MIN_LITERAL:
            pattern = re.compile(r"\s*.*?\s*".join(re.escape(_norm(p)) for p in parts) + r"\Z")
        (self.containers if container else self.titles)[path].append((_norm(title), pattern))

    def resolve(self, place: str) -> list[str]:
        place = place.removeprefix("./")
        if place in self.files:
            return [place]
        return [f for f in self.by_base[Path(place).name] if f.endswith("/" + place)]

    def holds(self, path: str, name: str) -> bool:
        if path.endswith(".py") and "::" in name and not IDENT.match(name):
            name = name.rsplit("::", 1)[1]
        if IDENT.match(name):
            base, *rest = re.split(r"::|/|\[", name)
            if path not in self.named.get(base, ()):
                return False
            text = _norm(self.text[path])
            return not (path.endswith(".go") and rest) or all(_norm(part) in text for part in rest)
        if path.endswith(".sh"):
            return all(word in self.text[path] for word in re.split(r"[ :.]+", name) if word)
        wanted = _norm(name)
        if not wanted:
            return False
        if any(wanted == title for title, _ in self.containers.get(path, ())):
            return True
        return any(self._is_test(path, rest) for rest in self._without_containers(path, wanted))

    def _without_containers(self, path: str, wanted: str) -> set[str]:
        """The name itself, and what is left of it after the describe, Feature or Rule names in front."""
        seen, todo = set(), [wanted]
        while todo:
            text = todo.pop()
            if text in seen:
                continue
            seen.add(text)
            for title, pattern in self.containers.get(path, ()):
                if title and text.startswith(title + " "):
                    todo.append(text[len(title) + 1:])
                elif pattern:
                    todo += [text[m.end():] for m in re.finditer(" ", text) if pattern.fullmatch(text[:m.start()])]
        return seen

    def _is_test(self, path: str, wanted: str) -> bool:
        for title, pattern in self.titles.get(path, ()):
            if wanted == title or (pattern and pattern.fullmatch(wanted)):
                return True
            if len(wanted) >= MIN_LITERAL and wanted in title:
                return True
        return False

    def anywhere(self, name: str) -> list[str]:
        if IDENT.match(name):
            base = re.split(r"::|/|\[", name)[0]
            return sorted(f for f in self.named.get(base, ()) if self.holds(f, name))
        wanted = _norm(name)
        if len(wanted) < 10:
            return []
        return sorted(f for f, titles in self.titles.items() if any(t == wanted for t, _ in titles))

    def inside(self, place: str, paths: list[str]) -> bool:
        if place in self.dirs:
            return any(p.startswith(place + "/") for p in paths)
        return any(f"/{place}/" in f"/{Path(p).parent.as_posix()}/" for p in paths)


def proofs(line: str, unit_dirs: dict[str, str]) -> list[tuple[str, str, str]]:
    """(place kind, place, name) per proof of a line; an empty name stands for the file itself.

    A quoted text is a name right after a file or another name. A quoted text of several words is one too right after a
    directory or the words test, scenario or e2e (place kind "text"). Elsewhere it is prose.
    """
    out: list[tuple[str, str, str]] = []
    kind = place = unit = ""
    end, chained, after_dir = 0, False, False
    line = BARE_TITLE.sub(lambda m: f"`{m[1]}` `{m[2]}`", line)
    for token in TOKEN.finditer(line):
        quoted = token[1] or token[2] or token[3]
        if not quoted and re.fullmatch(rf"and|unit|{FILLER}", token[4]):
            continue
        linked = chained and GAP.fullmatch(line[end:token.start()]) is not None
        titled = after_dir and GAP.fullmatch(line[end:token.start()]) is not None
        chained, after_dir, end = False, False, token.end()
        text = (quoted or token[4]).strip().rstrip(".,;:")
        file = FILE.match(text)
        if file and " " in file[1]:
            file = None
        folder = text.rstrip("/")
        if file:
            kind, place, chained = "file", file[1], True
            out.append((kind, place, (file[2] or "").strip()))
        elif IDENT.match(text):
            out.append((kind, place, text))
            chained = True
        elif quoted and folder in unit_dirs and not (linked and place.endswith((".ts", ".tsx"))):
            kind, place = "dir", unit_dirs[folder]
            unit, after_dir = place, True
        elif PACKAGE.fullmatch(folder) and "/" in folder:
            kind, place, after_dir = "dir", f"{unit}/{folder}" if unit else folder, True
        elif re.fullmatch(r"[\w.-]+(/[\w.-]+)+", folder):
            kind, place, after_dir = "dir", folder, True
        elif quoted and kind == "file" and linked and not text.startswith("make "):
            out.append((kind, place, text))
            chained = True
        elif quoted and " " in text and not COMMAND.match(text):
            if titled or AFTER_TEST_WORD.search(line[:token.start()]):
                out.append(("text", place if titled else "", text))
                chained = True
    return out


def pending_requirements(root: Path) -> dict[tuple[str, str], str]:
    """(capability, requirement) -> the open change that modifies or removes it."""
    out = {}
    for spec in sorted((root / "openspec/changes").glob("*/specs/*/spec.md")):
        if spec.parts[-4] == "archive":
            continue
        for block in re.split(r"^## ", spec.read_text("utf-8"), flags=re.M):
            if block.startswith(("MODIFIED", "REMOVED")):
                for title in re.findall(r"^### Requirement:\s*(.+?)\s*$", block, re.M):
                    out[spec.parent.name, title] = spec.parts[-4]
    return out


def _purpose(text: str) -> str:
    parts = re.split(r"^## Purpose\s*$", text, maxsplit=1, flags=re.M)
    return CLOSING.split(parts[1], maxsplit=1)[0].strip() if len(parts) == 2 else ""


def _proof_lines(text: str):
    """(line number, requirement, text after the mark with its indented continuation lines)."""
    lines = text.split("\n")
    requirement = ""
    for i, line in enumerate(lines):
        if title := re.match(r"### Requirement:\s*(.+?)\s*$", line):
            requirement = title[1]
        if MARK not in line:
            continue
        rest = [line.split(MARK, 1)[1].lstrip(": ")]
        for more in lines[i + 1:]:
            if not re.match(r"\s{2,}\S", more):
                break
            rest.append(more.strip())
        yield i + 1, requirement, " ".join(rest).strip()


def _line_findings(tree: Tree, cap: str, number: int, found: list[tuple[str, str, str]]) -> list[Finding]:
    out = []
    for kind, place, name in found:
        if kind == "file":
            files = tree.resolve(place)
            if not files:
                out.append(Finding("missing-file", cap, number, place, tuple(tree.by_base.get(Path(place).name, ()))))
            if not name or any(tree.holds(f, name) for f in files):
                continue
            where = tree.anywhere(name)
        elif kind == "text":
            where = [f for f in sorted(tree.titles) if tree.holds(f, name)]
            if where and (not place or tree.inside(place, where)):
                continue
        else:
            where = tree.anywhere(name)
            if where and (not place or tree.inside(place, where)):
                continue
        shown = f"{place} {name}".strip()
        out.append(Finding("elsewhere" if where else "missing", cap, number, shown, tuple(where)))
    return out


def check(root: Path, specs: Path | None = None, only: str = "") -> tuple[list[Finding], list[tuple[str, int, str]], int]:
    """The findings, the proof lines that name no test, and the number of proof lines."""
    tree = Tree(root)
    pending = pending_requirements(root) if specs is None else {}
    findings: list[Finding] = []
    unnamed = []
    total = 0
    for spec in sorted((specs or root / "openspec/specs").glob("*/spec.md")):
        cap, text = spec.parent.name, spec.read_text("utf-8")
        if only and cap != only:
            continue
        purpose = _purpose(text)
        if specs is None and (not purpose or purpose.startswith(PLACEHOLDER)):
            findings.append(Finding("purpose", cap, 1, purpose or "no Purpose section"))
        for number, requirement, line in _proof_lines(text):
            total += 1
            found = proofs(line, tree.unit_dirs)
            if not line:
                bad = [Finding("empty", cap, number, MARK)]
            elif not found:
                unnamed.append((cap, number, line))
                continue
            else:
                bad = _line_findings(tree, cap, number, found)
            change = pending.get((cap, requirement), "")
            findings += [Finding(f.kind, f.cap, f.line, f.proof, f.where, change) for f in bad]
    return findings, unnamed, total


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", type=Path, default=Path(__file__).resolve().parents[2])
    ap.add_argument("--specs", type=Path)
    ap.add_argument("--cap", default="")
    ap.add_argument("--unnamed", action="store_true")
    args = ap.parse_args(argv)
    findings, unnamed, total = check(args.root.resolve(), args.specs, args.cap)
    failing = [f for f in findings if not f.pending]
    for f in failing:
        print(f)
    for f in findings:
        if f.pending:
            print(f"pending ({f.pending}): {f}")
    if args.unnamed:
        for cap, number, line in unnamed:
            print(f"unnamed: openspec/specs/{cap}/spec.md:{number}: {line}")
    counts = Counter(f.kind for f in failing)
    for kind in counts:
        print(f"HOW TO FIX {kind}: {HINTS[kind]}")
    print(
        f"spec_proofs: {total} proof lines, {len(failing)} findings {dict(counts) or ''}, "
        f"{len(findings) - len(failing)} pending, {len(unnamed)} lines that name no test"
    )
    return 1 if failing else 0


if __name__ == "__main__":
    sys.exit(main())
