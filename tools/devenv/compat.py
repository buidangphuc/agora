"""Compare the contracts between contexts that move to a commit and the contexts that already run in an environment (plans/context-deploy, A4b)."""
import re
import subprocess
import sys
from pathlib import Path
from typing import NamedTuple

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "asdlc"))
import units  # noqa: E402

ALSO_SERVES = {"ai": ("chat", "recommendation"), "referral": ("sharing",)}
SHARED = "common"
STRING = r'"(?:\\.|[^"\\])*"|\'(?:\\.|[^\'\\])*\''
WORD = re.compile(rf"//[^\n]*|/\*.*?\*/|({STRING}|\w+|[^\w\s])", re.S)


class Refusal(NamedTuple):
    caller: str
    provider: str
    packages: tuple
    commits: tuple
    contexts: tuple
    add: str | None

    def __str__(self):
        names = ", ".join(f"platform/{p}" for p in self.packages)
        verb = "differ" if len(self.packages) > 1 else "differs"
        advice = f"add {self.add}" if self.add else f"move {' and '.join(self.contexts)} at one commit"
        return f"{self.caller} calls {self.provider}, but {names} {verb} between {self.commits[0][:9]} and {self.commits[1][:9]}: {advice}"


def git(root, *args):
    return subprocess.run(["git", *args], cwd=root, capture_output=True, text=True)


def context_of(unit_map, unit):
    return unit_map.context(unit) or ("edge" if unit.id == "gateway" else unit.id)


def contracts(unit_map):
    return f"{unit_map.path('proto')}/platform"


def packages(unit_map, unit_id):
    folder = unit_map.root / contracts(unit_map)
    return tuple(p for p in (unit_id, *ALSO_SERVES.get(unit_id, ())) if (folder / p).is_dir())


def words(root, commit, path):
    found = git(root, "show", f"{commit}:{path}")
    return [w for w in WORD.findall(found.stdout) if w] if found.returncode == 0 else None


def differing(root, folder, names, old, new):
    changed = git(root, "diff", "--name-only", "--no-renames", old, new, "--", *(f":(glob){folder}/{n}/**/*.proto" for n in names))
    if changed.returncode != 0:
        sys.exit(f"compat: {changed.stderr.strip()}")
    files = [f for f in changed.stdout.splitlines() if words(root, old, f) != words(root, new, f)]
    return tuple(n for n in names if any(f.startswith(f"{folder}/{n}/") for f in files))


def refusals(root, unit_map, services, moved, running):
    folder, commits = contracts(unit_map), {**running, **moved}
    released = unit_map.of_kind(*units.SERVICE_KINDS)
    place = {u.id: context_of(unit_map, u) for u in released}
    for context, commit in commits.items():
        if context not in place.values():
            sys.exit(f"compat: unknown context {context}")
        if git(root, "cat-file", "-e", f"{commit}:{folder}").returncode != 0:
            sys.exit(f"compat: commit {commit} of {context} has no contracts here; fetch it first")
    present = {u.id for u in released if place[u.id] in commits and (u.name or u.id) in services}
    found = []
    for caller in (u for u in released if u.id in present):
        for provider in (p for p in caller.calls if p in present):
            ends = (place[caller.id], place[provider])
            old, new = commits[ends[0]], commits[ends[1]]
            served = packages(unit_map, provider)
            if not served or old == new or not moved.keys() & set(ends):
                continue
            if changed := differing(root, folder, (*served, SHARED), old, new):
                staying = [c for c in ends if c not in moved]
                found.append(Refusal(caller.id, provider, changed, (old, new), ends, staying[0] if staying else None))
    return found
