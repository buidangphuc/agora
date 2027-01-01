"""tools/ci/parts.py: which parts a change starts, when a merge is not tested again, and what every ci.yaml says."""
import io
import json
import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools/ci"))
import parts  # noqa: E402

KNOWN = parts.checks(ROOT)


def chosen(*files):
    return {kind: found for kind, found in parts.selected(list(files), KNOWN).items() if found}


@pytest.mark.parametrize("files,wanted", [
    (["contexts/shop/shop/internal/a.go"], {"go": ["contexts/shop"]}),
    (["contexts/shop/migrations/shop/0002_a.up.sql", "apps/buyer/src/a.ts"], {"go": ["contexts/shop"], "web": ["apps/buyer"]}),
    (["contexts/ai/ai/app/a.py"], {"python": ["contexts/ai/ai"]}),
    (["contexts/ai/eval/a.go"], {"go": ["contexts/ai"]}),
    (["packages/python/modelregistry/src/a.py"], {"python": ["packages/python/modelregistry"]}),
    (["packages/go/pkg/a.go"], {"go": ["packages/go"], "compile_go": ["true"]}),
    (["go.sum"], {"go": ["packages/go"], "compile_go": ["true"]}),
    (["package-lock.json"], {"web": ["packages/web"], "compile_web": ["true"]}),
    (["contracts/platform/a.proto"], {"go": ["contracts"], "compile_go": ["true"], "compile_web": ["true"]}),
    (["contexts/shop/shop/README.md", "contexts/shop/shop/FEATURES.yaml", "tools/a.py", "infra/a.yaml", "e2e/a.py"], {}),
])
def test_a_change_starts_only_the_checks_of_its_part(files, wanted):
    assert chosen(*files) == wanted


def test_every_part_with_code_has_checks():
    units = yaml.safe_load((ROOT / "units.yaml").read_text())["units"]
    folders = {kind: [u["path"] for u in units.values() if u["kind"] == kind] for kind in ("go", "python", "web")}
    left = [p for kind, found in folders.items() for p in found if not any(p == known or p.startswith(f"{known}/") for known in KNOWN[kind])]
    assert left == ["contexts/ai/finetune"]


@pytest.fixture
def merged(tmp_path):
    def git(*args):
        return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@local", *args], cwd=tmp_path, check=True, capture_output=True, text=True).stdout.strip()

    def commit(name):
        (tmp_path / name).write_text(name)
        git("add", "-A")
        git("commit", "-q", "-m", name)

    git("init", "-q", "-b", "main")
    commit("base")
    git("switch", "-q", "-c", "work")
    commit("work")
    tip = git("rev-parse", "HEAD")
    git("switch", "-q", "main")
    return tmp_path, git, commit, tip


def merge(git):
    before = git("rev-parse", "main")
    git("merge", "-q", "--no-ff", "work", "-m", "merge")
    return before


@pytest.mark.parametrize("state", ["green", "red", "none"])
def test_a_merge_of_a_green_tree_is_not_tested_again(merged, state):
    root, git, _, tip = merged
    before = merge(git)
    assert parts.base_of_main(root, {before: "green", tip: state}.get) == (before, state == "green")


def test_a_merge_with_another_tree_is_tested(merged):
    root, git, commit, _ = merged
    commit("other")
    before = merge(git)
    assert parts.base_of_main(root, lambda c: "green") == (before, False)


def test_a_merge_after_a_red_one_tests_both(merged):
    root, git, commit, _ = merged
    good = git("rev-parse", "main")
    commit("broken")
    broken = git("rev-parse", "main")
    merge(git)
    assert parts.base_of_main(root, lambda c: "red" if c == broken else "green") == (good, False)


@pytest.mark.parametrize("statuses,wanted", [
    ([("ci / go (push)", "success"), ("ci / web (push)", "skipped"), ("ci / automatic (push)", "failure")], "green"),
    ([("ci / plan (push)", "success"), ("ci / go (push)", "failure")], "red"),
    ([("ci / plan (push)", "success"), ("ci / go (push)", "pending")], "red"),
    ([("ci / build (push)", "failure"), ("runner-check / toolchains (mac) (push)", "success")], "none"),
])
def test_only_the_checks_decide_whether_a_commit_is_green(monkeypatch, statuses, wanted):
    body = json.dumps({"statuses": [{"context": c, "status": s} for c, s in statuses]}).encode()
    monkeypatch.setattr(parts.urllib.request, "urlopen", lambda url, timeout: io.BytesIO(body))
    assert parts.state_of("0" * 40) == wanted


def test_an_unknown_status_is_not_green(monkeypatch):
    monkeypatch.setattr(parts, "GITEA", "http://127.0.0.1:9")
    assert parts.state_of("0" * 40) == "red"


def test_a_red_part_does_not_hide_the_others(monkeypatch, capsys):
    ran = []
    monkeypatch.setattr(parts, "checks", lambda: {"go": {"a": ["one"], "b": ["two"]}, "web": {}, "python": {}})
    monkeypatch.setattr(parts, "prepare", lambda kind: [])
    monkeypatch.setattr(parts, "shell", lambda command, folder, **env: ran.append((folder, command)) or command != "one")
    monkeypatch.setattr(parts, "git", lambda *args: "base")
    assert parts.run("go", ["a", "b"], "base", False) == 1
    assert ("b", "two") in ran and [c for f, c in ran if f == "." and "gitleaks" in c and "-- a" in c]
    assert capsys.readouterr().out.endswith("go: red: a\n")
    assert "BASE" not in parts.os.environ


def test_every_check_of_the_repository_runs_and_the_red_ones_are_named(monkeypatch, capsys):
    ran = []
    monkeypatch.setattr(parts, "git", lambda *args: "base")
    monkeypatch.setitem(parts.WHOLE, "repo", lambda base: {"a": "one", "b": "two"})
    monkeypatch.setattr(parts, "shell", lambda command, folder: ran.append(command) or command != "one")
    assert parts.whole("repo", "main") == 1
    assert ran == ["one", "two"] and capsys.readouterr().out.endswith("repo: red: a\n")


@pytest.mark.parametrize("tested, wanted", [(False, "repo=true\n"), (True, "repo=\n")])
def test_the_checks_of_the_repository_run_unless_the_tree_was_green(monkeypatch, capsys, tested, wanted):
    monkeypatch.setattr(parts, "base_of_main", lambda root: ("HEAD", tested))
    parts.plan("HEAD", True)
    assert wanted in capsys.readouterr().out


def test_carrier_names_are_refused_for_every_change():
    assert "python3 tools/asdlc/carrier_names.py" in parts.repo_checks("base").values()


def test_the_checks_of_the_repository_exist():
    for command in parts.repo_checks("base").values():
        assert (ROOT / command.split()[1]).is_file(), command


@pytest.mark.parametrize("files, wanted", [
    (["tools/ci/parts.py"], True), (["infra/gitops/chart/a.yaml"], True), (["units.yaml"], True), (["apps/buyer/Dockerfile"], True), (["contexts/shop/ci.yaml"], True),
    (["contexts/shop/shop/internal/a.go", "infra/cluster/README.md", "infra/gitops/FEATURES.yaml"], False),
])
def test_the_tools_are_tested_when_they_changed(monkeypatch, capsys, files, wanted):
    monkeypatch.setattr(parts, "git", lambda *args, root=None: "\n".join(files))
    parts.plan("base", False)
    assert ("tools=true\n" in capsys.readouterr().out) == wanted


def test_an_unknown_base_is_an_error():
    with pytest.raises(subprocess.CalledProcessError):
        parts.whole("repo", "no-such-ref")


def test_new_go_code_is_linted():
    lint = next(c for c in parts.commands_of("go", "contexts/shop", "default") if "golangci-lint" in c)
    assert "packages/go/.golangci.yml" in lint and '--new-from-merge-base="$BASE"' in lint


def test_the_contract_is_compared_with_the_base():
    commands = KNOWN["go"]["contracts"]
    assert "buf lint" in commands
    assert any(c.startswith("buf breaking") and 'git merge-base "$BASE" HEAD' in c for c in commands)


def test_the_go_cache_loses_what_was_not_used_for_the_longest_time(tmp_path, capsys):
    (tmp_path / "ab").mkdir()
    for age, name in enumerate(("new-d", "middle-a", "old-d", "oldest-d")):
        file = tmp_path / "ab" / name
        file.write_bytes(b"x" * 100)
        parts.os.utime(file, (1000 - age, 1000 - age))
    (tmp_path / "trim.txt").write_text("1")
    parts.trim_go_cache(tmp_path, 250)
    assert sorted(f.name for f in tmp_path.glob("*/*")) == ["middle-a", "new-d"] and (tmp_path / "trim.txt").exists()
    capsys.readouterr()
    parts.trim_go_cache(tmp_path, 250)
    assert capsys.readouterr().out == "" and len(list(tmp_path.glob("*/*"))) == 2


@pytest.mark.parametrize(("kind", "cache", "trimmed"), [("go", "/cache/go-build", True), ("go", "/Users/me/Library/Caches/go-build", False), ("go", None, False), ("web", "/cache/go-build", False)])
def test_only_the_cache_of_the_ci_is_trimmed_also_after_a_red_part(monkeypatch, kind, cache, trimmed):
    seen = []
    monkeypatch.setattr(parts, "checks", lambda: {"go": {"a": ["one"]}, "web": {"a": ["one"]}, "python": {}})
    monkeypatch.setattr(parts, "prepare", lambda kind: [])
    monkeypatch.setattr(parts, "shell", lambda command, folder, **env: False)
    monkeypatch.setattr(parts, "git", lambda *args: "base")
    monkeypatch.setattr(parts, "trim_go_cache", lambda folder, limit: seen.append((str(folder), limit)))
    monkeypatch.delenv("GOCACHE", raising=False)
    if cache:
        monkeypatch.setenv("GOCACHE", cache)
    assert parts.run(kind, ["a"], "base", False) == 1
    assert seen == ([(cache, 5 * 10**9)] if trimmed else [])
