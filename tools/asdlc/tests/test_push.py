"""The hook pre-push against bare repositories in place of Gitea and GitHub, and a fake API."""
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools/ci"))
import push  # noqa: E402

GITHUB = "https://github.com/x/agora.git"


def git(cwd, *args, check=True):
    cmd = ["git", "-c", "user.name=t", "-c", "user.email=t@local", *args]
    done = subprocess.run(cmd, cwd=cwd, capture_output=True, text=True)
    assert not check or done.returncode == 0, done.stderr
    return done if not check else done.stdout.strip()


class Clone:
    def __init__(self, folder):
        self.root, self.hub, self.origin = folder / "work", folder / "gitea.git", folder / "github.git"
        for bare in (self.hub, self.origin):
            git(folder, "init", "-q", "--bare", "-b", "main", str(bare))
        git(folder, "clone", "-q", str(self.origin), str(self.root))
        for name in ("tools/githooks/pre-push", "tools/githooks/install.sh", "tools/ci/push.py", "tools/devenv/gitea.py"):
            (self.root / name).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(ROOT / name, self.root / name)
        self.commit("base")
        git(self.root, "push", "-q", "origin", "HEAD:main")
        git(self.root, "fetch", "-q")
        git(self.root, "switch", "-q", "-c", "work")

    def commit(self, message, file="x.py"):
        (self.root / file).parent.mkdir(parents=True, exist_ok=True)
        (self.root / file).write_text(message)
        git(self.root, "add", "-A")
        git(self.root, "commit", "-q", "-m", message)

    def head(self):
        return git(self.root, "rev-parse", "HEAD")

    def in_gitea(self, branch="work"):
        return git(self.hub, "for-each-ref", "--format=%(objectname)", f"refs/heads/{branch}")

    def ask(self, commit=None, branch="work", url=GITHUB, timeout=9):
        return push.main(url, [f"refs/heads/work {commit or self.head()} refs/heads/{branch} {'0' * 40}"], self.root, timeout)


class Api:
    def __init__(self):
        self.run = {"id": 7, "path": "ci.yaml@refs/heads/work", "status": "completed", "conclusion": "success", "html_url": "http://gitea/runs/7"}
        self.jobs = [{"name": "go", "conclusion": "success"}, {"name": "web", "conclusion": "skipped"}]
        self.known = False

    def __call__(self, path):
        if "/jobs" in path:
            return {"jobs": self.jobs}
        first, self.known = not self.known, True
        return {"workflow_runs": [] if first or not self.run else [self.run]}


@pytest.fixture
def clone(tmp_path, monkeypatch):
    made = Clone(tmp_path)
    monkeypatch.setattr(push.gitea, "SECRET", tmp_path / "password")
    monkeypatch.setattr(push.gitea, "remote", lambda repo: str(made.hub))
    monkeypatch.setattr(push.gitea, "git_env", dict)
    monkeypatch.setattr(push.time, "sleep", lambda s: None)
    return made


@pytest.fixture
def api(monkeypatch):
    fake = Api()
    monkeypatch.setattr(push, "api", fake)
    return fake


def test_a_push_waits_for_the_ci_of_its_commit(clone, api, capsys):
    clone.commit("feat: x")
    assert clone.ask() == 0
    assert clone.in_gitea() == clone.head()
    assert "http://gitea/runs/7" in capsys.readouterr().err


def test_a_commit_with_a_result_is_not_run_again(clone, api):
    clone.commit("feat: x")
    api.known = True
    assert clone.ask() == 0
    assert clone.in_gitea() == ""


def test_a_red_run_refuses_the_push_and_names_the_red_jobs(clone, api, capsys):
    clone.commit("feat: x")
    api.run["conclusion"] = api.jobs[0]["conclusion"] = "failure"
    assert clone.ask() == 1
    assert "red: go" in capsys.readouterr().err


@pytest.mark.parametrize("change, message", [
    (None, "started no run"),
    ({"path": "deploy.yaml@refs/heads/work"}, "started no run"),
    ({"status": "in_progress"}, "no result after 0 s"),
])
def test_no_run_or_no_result_is_an_error(clone, api, change, message):
    clone.commit("feat: x")
    api.run = change and {**api.run, **change}
    with pytest.raises(SystemExit, match=message):
        clone.ask(timeout=0)


def test_changes_that_are_not_committed_do_not_matter(clone, api):
    clone.commit("feat: x")
    (clone.root / "x.py").write_text("dirty")
    assert clone.ask() == 0
    assert clone.in_gitea() == clone.head()


def test_main_is_refused(clone, api):
    clone.commit("feat: x")
    assert clone.ask(branch="main") == 1
    assert clone.in_gitea("main") == ""


def test_a_rewritten_branch_replaces_the_copy_in_gitea(clone, api):
    clone.commit("feat: x")
    clone.ask()
    git(clone.root, "commit", "-q", "--amend", "-m", "feat: y")
    api.known = False
    assert clone.ask() == 0
    assert clone.in_gitea() == clone.head()


@pytest.mark.parametrize("message, file", [("docs: x", "docs/a.md"), ("docs: x", "plans/b.md"), ("wip: half", "x.py")])
def test_documents_and_backups_need_no_run(clone, message, file, monkeypatch):
    monkeypatch.setattr(push, "api", lambda path: pytest.fail("Gitea was asked"))
    clone.commit(message, file)
    assert clone.ask() == 0
    assert clone.in_gitea() == ""


@pytest.mark.parametrize("file, note", [
    ("contexts/shop/a.go", "without an OpenSpec change"),
    ("contexts/shop/migrations/shop/2_a.up.sql", "make check UNIT"),
    ("contexts/payment/payment/a.go", "make check UNIT"),
])
def test_a_push_says_what_nothing_checks(clone, api, capsys, file, note):
    clone.commit("fix: x", file)
    assert clone.ask() == 0
    assert note in capsys.readouterr().err


@pytest.mark.parametrize("url, asked", [("http://127.0.0.1:3030/ci/agora.git", False), (GITHUB, True), ("http://127.0.0.1.example.com/ci/agora.git", True)])
def test_only_the_gitea_of_this_machine_takes_an_untested_commit(clone, api, url, asked):
    clone.commit("feat: x")
    api.run["conclusion"] = "failure"
    assert (clone.ask(url=url) != 0) == asked


def test_the_login_is_never_in_the_arguments_or_the_output(clone, api, monkeypatch, capfd):
    clone.commit("feat: x")
    seen, real = [], push.gitea.run

    def spy(cmd, **kw):
        seen.append(" ".join(map(str, cmd)))
        return real(cmd, **kw)

    monkeypatch.setattr(push.gitea, "run", spy)
    clone.ask()
    out = capfd.readouterr()
    shown = "\n".join(seen) + out.out + out.err
    assert seen and push.gitea.password() not in shown and push.gitea.authorization().split()[1] not in shown


def test_git_push_asks_the_hook(clone):
    git(clone.root, "config", "core.hooksPath", "tools/githooks")
    clone.commit("wip: half")
    pushed = git(clone.root, "push", "origin", "work", check=False)
    assert pushed.returncode == 0 and "backup" in pushed.stderr
    refused = git(clone.root, "push", "origin", "work:main", check=False)
    assert refused.returncode != 0 and "pull request" in refused.stderr
    assert git(clone.root, "push", "origin", "--delete", "work", check=False).returncode == 0


def test_the_install_keeps_a_path_that_somebody_set(clone):
    def install():
        return subprocess.run(["bash", "tools/githooks/install.sh"], cwd=clone.root, capture_output=True, text=True)

    assert "are on" in install().stdout
    assert install().stdout == ""
    git(clone.root, "config", "core.hooksPath", "elsewhere")
    assert "elsewhere" in install().stderr
    assert git(clone.root, "config", "core.hooksPath") == "elsewhere"
