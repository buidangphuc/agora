"""push.py against a bare repository in place of Gitea and GitHub, and a fake API."""
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools/ci"))
import push  # noqa: E402


def git(cwd, *args):
    cmd = ["git", "-c", "user.name=t", "-c", "user.email=t@local", *args]
    return subprocess.run(cmd, cwd=cwd, check=True, capture_output=True, text=True).stdout.strip()


class Clone:
    def __init__(self, folder):
        self.root, self.hub, self.origin = folder / "work", folder / "gitea.git", folder / "github.git"
        for bare in (self.hub, self.origin):
            git(folder, "init", "-q", "--bare", "-b", "main", str(bare))
        git(folder, "clone", "-q", str(self.origin), str(self.root))
        for name in ("tools/githooks/pre-push", "tools/asdlc/gate_stamp.sh"):
            (self.root / name).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(ROOT / name, self.root / name)
        self.commit("base")
        git(self.root, "push", "-q", "origin", "HEAD:main")
        git(self.root, "fetch", "-q")
        git(self.root, "switch", "-q", "-c", "work")
        git(self.root, "config", "core.hooksPath", "tools/githooks")
        self.commit("feat: x")

    def commit(self, message):
        (self.root / "x.py").write_text(message)
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "-m", message)

    def head(self):
        return git(self.root, "rev-parse", "HEAD")

    def has(self, bare):
        return git(bare, "for-each-ref", "--format=%(objectname)", "refs/heads/work")

    def stamp(self):
        file = self.root / ".git/agora-gate" / self.head()
        return file.read_text() if file.exists() else ""


class Api:
    def __init__(self):
        self.run = {"id": 7, "path": "ci.yaml@refs/heads/work", "head_branch": "work", "status": "completed",
                    "conclusion": "success", "html_url": "http://gitea/runs/7"}
        self.jobs = [{"name": "go", "conclusion": "success"}, {"name": "web", "conclusion": "skipped"}]

    def __call__(self, path):
        if "/jobs" in path:
            return {"jobs": self.jobs}
        return {"workflow_runs": [self.run] if self.run else []}


@pytest.fixture
def clone(tmp_path, monkeypatch):
    made = Clone(tmp_path)
    monkeypatch.setattr(push.gitea, "SECRET", tmp_path / "password")
    monkeypatch.setattr(push.gitea, "remote", lambda repo: str(made.hub))
    monkeypatch.setattr(push.gitea, "git_env", lambda: {"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "core.hooksPath", "GIT_CONFIG_VALUE_0": "/dev/null"})
    monkeypatch.setattr(push.time, "sleep", lambda s: None)
    return made


@pytest.fixture
def api(monkeypatch):
    fake = Api()
    monkeypatch.setattr(push, "api", fake)
    return fake


def test_a_green_run_stamps_and_opens_github(clone, api, capsys):
    assert push.main(["--github"], root=clone.root) == 0
    assert clone.stamp() == "ci PASS\n"
    assert clone.has(clone.hub) == clone.has(clone.origin) == clone.head()
    assert "http://gitea/runs/7" in capsys.readouterr().out


def test_without_the_flag_github_is_left_alone(clone, api):
    assert push.main([], root=clone.root) == 0
    assert clone.has(clone.origin) == ""


def test_a_red_run_writes_no_stamp_and_names_the_red_jobs(clone, api, capsys):
    api.run["conclusion"] = "failure"
    api.jobs[0]["conclusion"] = "failure"
    assert push.main(["--github"], root=clone.root) == 1
    assert "red: go" in capsys.readouterr().err
    assert clone.stamp() == "" and clone.has(clone.origin) == ""


@pytest.mark.parametrize("change, message", [
    (None, "started no run"),
    ({"path": "deploy.yaml@refs/heads/work"}, "started no run"),
    ({"status": "in_progress"}, "no result after 0 s"),
])
def test_no_run_or_no_result_is_an_error(clone, api, change, message):
    api.run = change and {**api.run, **change}
    with pytest.raises(SystemExit, match=message):
        push.main(["--timeout", "0"], root=clone.root)
    assert clone.stamp() == ""


def test_a_commit_made_during_the_run_is_not_stamped(clone, api, monkeypatch):
    def moved(path):
        if "/jobs" in path:
            clone.commit("feat: y")
        return api(path)

    monkeypatch.setattr(push, "api", moved)
    with pytest.raises(SystemExit, match="moved during the run"):
        push.main([], root=clone.root)
    assert clone.stamp() == ""


def test_main_and_a_dirty_tree_are_refused(clone, api):
    (clone.root / "x.py").write_text("dirty")
    with pytest.raises(SystemExit, match="has changes"):
        push.main([], root=clone.root)
    git(clone.root, "checkout", "-q", "x.py")
    git(clone.root, "switch", "-q", "main")
    with pytest.raises(SystemExit, match="main"):
        push.main([], root=clone.root)
    assert clone.has(clone.hub) == ""


def test_a_rewritten_branch_replaces_the_copy_in_gitea(clone, api):
    push.main([], clone.root)
    git(clone.root, "commit", "-q", "--amend", "-m", "feat: y")
    assert push.main([], clone.root) == 0
    assert clone.has(clone.hub) == clone.head()


def test_the_login_is_never_in_the_arguments_or_the_output(clone, api, monkeypatch, capfd):
    seen, real = [], push.gitea.run

    def spy(cmd, **kw):
        seen.append(" ".join(map(str, cmd)))
        return real(cmd, **kw)

    monkeypatch.setattr(push.gitea, "run", spy)
    push.main([], root=clone.root)
    out = capfd.readouterr()
    shown = "\n".join(seen) + out.out + out.err
    assert seen and push.gitea.password() not in shown and push.gitea.authorization().split()[1] not in shown
