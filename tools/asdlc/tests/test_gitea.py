import plistlib
import re
import stat
import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools/devenv"))
import gitea  # noqa: E402

CLUSTER = ROOT / "infra/cluster"


def git(cwd, *args):
    cmd = ["git", "-c", "user.name=t", "-c", "user.email=t@local", *args]
    return subprocess.run(cmd, cwd=cwd, check=True, capture_output=True, text=True).stdout.strip()


def commit(repo, name, text):
    path = Path(repo) / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)
    git(repo, "add", "-A")
    git(repo, "commit", "-q", "-m", name)
    return git(repo, "rev-parse", "HEAD")


def files(bare):
    return set(git(bare, "ls-tree", "-r", "--name-only", "main").split())


@pytest.fixture(autouse=True)
def home(tmp_path, monkeypatch):
    monkeypatch.setattr(gitea, "SECRET", tmp_path / "config/gitea-password")
    monkeypatch.setattr(gitea, "STATE", tmp_path / "state")
    monkeypatch.setattr(gitea, "AGENTS", tmp_path / "LaunchAgents")
    return tmp_path


@pytest.fixture
def hosted(tmp_path, monkeypatch):
    for name in ("gitops", "agora"):
        git(tmp_path, "init", "-q", "--bare", "-b", "main", f"{name}.git")
    monkeypatch.setattr(gitea, "remote", lambda repo: str(tmp_path / f"{repo}.git"))
    seed = tmp_path / "seed"
    git(tmp_path, "clone", "-q", str(tmp_path / "gitops.git"), "seed")
    git(seed, "checkout", "-q", "-B", "main")
    commit(seed, "a.yaml", "a")
    git(seed, "push", "-q", "origin", "main")
    return tmp_path


@pytest.fixture
def calls(monkeypatch):
    seen = []

    def fake(cmd, **kw):
        seen.append(([str(c) for c in cmd], kw))
        text = "token-1\n" if "generate-runner-token" in cmd else ""
        return subprocess.CompletedProcess(cmd, 0, text, "")

    monkeypatch.setattr(gitea, "run", fake)
    monkeypatch.setattr(gitea, "wait_ready", lambda: None)
    monkeypatch.setattr(gitea, "ensure_repos", lambda: None)
    monkeypatch.setattr(gitea, "container_state", lambda: None)
    return seen


def command(calls, *words):
    return next(c for c, _ in calls if all(w in c for w in words))


def test_gitea_is_private_to_the_machine_and_keeps_its_data(calls):
    gitea.up()
    cmd = command(calls, "docker", "run")
    ports = [cmd[i + 1] for i, a in enumerate(cmd) if a == "-p"]
    assert ports == ["127.0.0.1:3030:3000"]
    mounts = {cmd[i + 1] for i, a in enumerate(cmd) if a == "-v"}
    assert mounts == {"agora-gitea-data:/var/lib/gitea", "agora-gitea-config:/etc/gitea"}
    major, minor, _ = re.fullmatch(r"(?:docker\.io/)?gitea/gitea:(\d+)\.(\d+)\.(\d+)-rootless", cmd[-1]).groups()
    assert (int(major), int(minor)) >= (1, 26)
    assert "GITEA__service__DISABLE_REGISTRATION=true" in cmd
    assert not {"--user", "-u", "--privileged"} & set(cmd)


def test_a_gitea_that_does_not_answer_is_an_error(monkeypatch):
    seen = []

    def fake(cmd, **kw):
        seen.append([str(c) for c in cmd])
        return subprocess.CompletedProcess(cmd, 1 if "inspect" in cmd else 0, "", "")

    monkeypatch.setattr(gitea, "run", fake)
    monkeypatch.setattr(gitea, "ADDRESS", "127.0.0.1:1")
    monkeypatch.setenv("GITEA_HOST", "127.0.0.1:1")
    monkeypatch.setattr(gitea.time, "sleep", lambda s: None)
    with pytest.raises(SystemExit, match="docker logs agora-gitea"):
        gitea.up()
    assert not [c for c in seen if "exec" in c]


def test_the_cluster_address_of_gitea_stays():
    docs = [d for d in yaml.safe_load_all((CLUSTER / "gitea/gitea.yaml").read_text()) if d]
    assert {d["kind"] for d in docs} == {"Namespace", "Service"}
    service = next(d for d in docs if d["kind"] == "Service")
    assert (service["metadata"]["name"], service["metadata"]["namespace"]) == ("gitea-http", "gitea")
    assert service["spec"]["type"] == "ExternalName"
    assert service["spec"]["externalName"] == gitea.CONTAINER
    assert [p["port"] for p in service["spec"]["ports"]] == [3000]
    sources = []
    for path in [*(CLUSTER / "argocd").glob("*.yaml"), *(ROOT / "infra/gitops").glob("*/appset-*.yaml")]:
        sources += re.findall(r"repoURL: (http://\S+gitops\.git)", path.read_text())
    assert len(sources) > 5 and set(sources) == {"http://gitea-http.gitea.svc.cluster.local:3000/ci/gitops.git"}


def test_deleting_the_cluster_keeps_gitea_and_the_registry():
    plan = subprocess.run(["make", "-n", "-C", str(CLUSTER), "cluster-down"], check=True, capture_output=True, text=True).stdout
    assert "kind delete cluster --name marketplace" in plan
    assert "docker" not in plan
    assert "gitea" not in plan


def test_the_password_is_generated_once_and_never_shown(hosted, monkeypatch, capfd):
    first = gitea.password()
    assert len(first) >= 32 and gitea.password() == first
    assert stat.S_IMODE(gitea.SECRET.stat().st_mode) == 0o600
    seen, real = [], gitea.run

    def spy(cmd, **kw):
        seen.append(" ".join(map(str, cmd)))
        return real(cmd, **kw)

    monkeypatch.setattr(gitea, "run", spy)
    gitea.write("change", lambda tree: (tree / "b.yaml").write_text("b"))
    out = capfd.readouterr()
    assert seen and first not in "\n".join(seen) + out.out + out.err
    monkeypatch.undo()
    assert first not in gitea.remote("gitops")


def test_two_writers_at_the_same_time_lose_nothing(hosted):
    other, tries = hosted / "seed", []

    def change(tree):
        tries.append(1)
        if len(tries) == 1:
            commit(other, "fast.yaml", "fast")
            git(other, "push", "-q", "origin", "main")
        (tree / "slow.yaml").write_text("slow")

    gitea.write("slow", change)
    assert len(tries) == 2
    assert files(hosted / "gitops.git") == {"a.yaml", "fast.yaml", "slow.yaml"}


def test_a_write_without_a_change_makes_no_commit(hosted):
    before = git(hosted / "gitops.git", "rev-parse", "main")
    gitea.write("nothing", lambda tree: None)
    assert git(hosted / "gitops.git", "rev-parse", "main") == before


def test_no_git_process_outlives_the_scratch_copy(hosted, monkeypatch):
    trace = hosted / "trace"
    git(hosted / "gitops.git", "config", "receive.autogc", "false")
    monkeypatch.setenv("GIT_TRACE", str(trace))
    gitea.write("new", lambda tree: (tree / "new.yaml").write_text("new"))
    assert "git push" in trace.read_text() and "maintenance run" not in trace.read_text()


@pytest.mark.parametrize("host", ["github.com", "10.0.0.5:3030", "127.0.0.1.example.com:3030", "localhost@example.com"])
def test_a_foreign_host_is_refused(monkeypatch, calls, host):
    monkeypatch.setenv("GITEA_HOST", host)
    with pytest.raises(SystemExit, match="not a Gitea on this machine"):
        gitea.write("x", lambda tree: None)
    assert calls == []


@pytest.fixture
def github(tmp_path, hosted):
    git(tmp_path, "init", "-q", "-b", "main", "github")
    repo = tmp_path / "github"
    commit(repo, "one", "1")
    git(repo, "branch", "feature")
    return repo


def test_the_poller_copies_a_new_main_once(hosted, github, monkeypatch):
    gitea.mirror(str(github))
    head = commit(github, "two", "2")
    gitea.mirror(str(github))
    copy = hosted / "agora.git"
    assert git(copy, "rev-parse", "main") == head
    assert git(copy, "for-each-ref", "--format=%(refname)") == "refs/heads/main"
    seen, real = [], gitea.run

    def spy(cmd, **kw):
        seen.append(cmd)
        return real(cmd, **kw)

    monkeypatch.setattr(gitea, "run", spy)
    gitea.mirror(str(github))
    assert not [c for c in seen if "push" in c]


def test_the_poller_never_rewrites_the_copy(hosted, github):
    gitea.mirror(str(github))
    local = hosted / "local"
    git(hosted, "clone", "-q", str(hosted / "agora.git"), "local")
    foreign = commit(local, "foreign", "x")
    git(local, "push", "-q", "origin", "main")
    commit(github, "two", "2")
    with pytest.raises(SystemExit, match="diverged"):
        gitea.mirror(str(github))
    assert git(hosted / "agora.git", "rev-parse", "main") == foreign


@pytest.fixture
def tools(tmp_path, monkeypatch):
    found = {t: str(tmp_path / f"bin-{t}" / t) for t in gitea.TOOLS}
    monkeypatch.setattr(gitea.shutil, "which", lambda name, **kw: found.get(name))
    return found


def test_the_runner_is_limited_to_one_repository_and_one_job(calls, tools):
    gitea.runner_install()
    token = command(calls, "generate-runner-token")
    assert token[token.index("--scope") + 1] == "ci/agora"
    register = command(calls, "register")
    assert register[register.index("--labels") + 1] == "mac:host"
    config = yaml.safe_load((gitea.STATE / "runner/config.yaml").read_text())
    assert config["runner"]["capacity"] == 1
    assert config["runner"]["labels"] == ["mac:host"]
    assert not any("token-1" in " ".join(c) for c, _ in calls)


def test_the_background_programs_find_the_toolchains(calls, tools):
    gitea.runner_install()
    plists = {p.name: plistlib.loads(p.read_bytes()) for p in gitea.AGENTS.glob("*.plist")}
    assert set(plists) == {"local.agora.gitea-runner.plist", "local.agora.gitea-mirror.plist"}
    secret = gitea.password()
    for name, doc in plists.items():
        assert doc["RunAtLoad"] is True
        path = doc["EnvironmentVariables"]["PATH"].split(":")
        assert {str(Path(p).parent) for p in tools.values()} <= set(path)
        assert secret not in (gitea.AGENTS / name).read_text()
    assert plists["local.agora.gitea-mirror.plist"]["StartInterval"] == 60
    assert Path(plists["local.agora.gitea-mirror.plist"]["ProgramArguments"][1]).is_relative_to(gitea.STATE)


@pytest.mark.parametrize("missing", ["gitea-runner", "docker"])
def test_a_missing_program_is_named(calls, tools, missing):
    del tools[missing]
    with pytest.raises(SystemExit, match=missing):
        gitea.runner_install()
    assert not [c for c, _ in calls if "register" in c]
    assert not gitea.AGENTS.exists()


def test_publishing_keeps_the_state_of_an_environment(hosted):
    root, bare = hosted / "agora", hosted / "gitops.git"
    envs = root / "infra/gitops/envs"
    for env in ("dev", "gone"):
        (envs / env).mkdir(parents=True)
        (envs / env / "state.yaml").write_text("running: true\n")
        (envs / env / "values.yaml").write_text("a: 1\n")
    gitea.publish(root)
    gitea.write("off", lambda tree: [(tree / f"envs/{env}/state.yaml").write_text("running: false\n") for env in ("dev", "gone")])
    (envs / "dev/values.yaml").write_text("a: 2\n")
    (envs / "staging").mkdir()
    (envs / "staging/state.yaml").write_text("running: false\n")
    for name in ("state.yaml", "values.yaml"):
        (envs / "gone" / name).unlink()
    gitea.publish(root)
    assert git(bare, "show", "main:envs/dev/state.yaml") == "running: false"
    assert git(bare, "show", "main:envs/dev/values.yaml") == "a: 2"
    assert files(bare) == {"envs/dev/state.yaml", "envs/dev/values.yaml", "envs/staging/state.yaml"}
