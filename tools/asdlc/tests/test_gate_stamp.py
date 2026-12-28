import shutil
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]


class Clone:
    def __init__(self, folder):
        self.root = folder / "work"
        self.git("init", "-q", "--bare", "-b", "main", str(folder / "hub.git"), cwd=folder)
        self.git("clone", "-q", str(folder / "hub.git"), str(self.root), cwd=folder)
        for name in ("tools/githooks/pre-push", "tools/githooks/install.sh", "tools/asdlc/gate_stamp.sh"):
            (self.root / name).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(ROOT / name, self.root / name)
        self.save("base")
        assert self.git("push", "-q", "origin", "HEAD:main").returncode == 0
        self.git("fetch", "-q")
        self.git("switch", "-q", "-c", "work")
        self.installed = self.install()

    def run(self, *cmd, cwd=None):
        return subprocess.run(cmd, cwd=cwd or self.root, capture_output=True, text=True)

    def git(self, *args, cwd=None):
        return self.run("git", "-c", "user.name=t", "-c", "user.email=t@local", *args, cwd=cwd)

    def install(self):
        return self.run("bash", "tools/githooks/install.sh")

    def save(self, message, **files):
        for name, text in files.items():
            file = self.root / name.replace("__", "/")
            file.parent.mkdir(parents=True, exist_ok=True)
            file.write_text(text)
        self.git("add", "-A")
        assert self.git("commit", "-q", "--allow-empty", "-m", message).returncode == 0

    def prove(self, *jobs, result="PASS"):
        for job in jobs:
            assert self.run("bash", "tools/asdlc/gate_stamp.sh", "write", job, result).returncode == 0

    def push(self, *args):
        return self.git("push", "-q", "origin", *(args or ("work",)))


@pytest.fixture
def clone(tmp_path):
    return Clone(tmp_path)


def test_a_push_needs_the_ci_of_that_commit(clone):
    clone.save("feat: x", **{"tools__x.py": "1"})
    refused = clone.push()
    assert refused.returncode != 0 and "ci (not run)" in refused.stderr and "tools/ci/push.py --github" in refused.stderr
    clone.prove("ci")
    assert clone.push().returncode == 0
    clone.save("feat: y", **{"tools__x.py": "2"})
    assert clone.push().returncode != 0


def test_the_last_result_counts(clone):
    clone.save("feat: x", **{"tools__x.py": "1"})
    clone.prove("ci")
    clone.prove("ci", result="FAIL")
    assert "ci (FAIL)" in clone.push().stderr
    clone.prove("ci")
    assert clone.push().returncode == 0


def test_a_tree_with_changes_proves_no_commit(clone):
    clone.save("feat: x", **{"tools__x.py": "1"})
    (clone.root / "tools/x.py").write_text("2")
    clone.prove("ci")
    assert "ci (not run)" in clone.push().stderr


def test_the_mac_run_writes_no_stamp(clone):
    shutil.copy(ROOT / "tools/asdlc/ci_local.sh", clone.root / "tools/asdlc")
    clone.save("feat: x")
    assert clone.run("bash", "tools/asdlc/ci_local.sh", "nonsense").returncode == 1
    assert not (clone.root / ".git/agora-gate").exists()


def test_documents_need_nothing(clone):
    clone.save("docs: x", **{"docs__a.md": "1", "plans__b.md": "1"})
    assert clone.push().returncode == 0


def test_a_wip_commit_is_a_backup(clone):
    clone.save("wip: half", **{"tools__x.py": "1"})
    pushed = clone.push()
    assert pushed.returncode == 0 and "backup" in pushed.stderr


def test_code_without_a_change_gets_a_note(clone):
    clone.save("fix: x", **{"contexts__a.go": "1"})
    clone.prove("ci")
    pushed = clone.push()
    assert pushed.returncode == 0 and "without an OpenSpec change" in pushed.stderr


def test_a_branch_can_be_deleted(clone):
    clone.save("wip", **{"tools__x.py": "1"})
    clone.push()
    assert clone.push("--delete", "work").returncode == 0


def test_the_install_keeps_a_path_that_somebody_set(clone):
    assert "are on" in clone.installed.stdout
    assert clone.install().stdout == ""
    clone.git("config", "core.hooksPath", "elsewhere")
    assert "elsewhere" in clone.install().stderr
    assert clone.git("config", "core.hooksPath").stdout.strip() == "elsewhere"


@pytest.mark.parametrize("url,asked", [("http://127.0.0.1:3030/ci/agora.git", False), ("https://github.com/ci/agora.git", True),
                                       ("http://127.0.0.1.example.com/ci/agora.git", True)])
def test_only_the_gitea_of_this_machine_takes_an_untested_commit(clone, url, asked):
    clone.save("feat: x", **{"tools__x.py": "1"})
    commit = clone.git("rev-parse", "HEAD").stdout.strip()
    done = subprocess.run(["bash", "tools/githooks/pre-push", "gitea", url], cwd=clone.root, input=f"refs/heads/work {commit} refs/heads/work {'0' * 40}\n", capture_output=True, text=True)
    assert (done.returncode != 0) == asked
