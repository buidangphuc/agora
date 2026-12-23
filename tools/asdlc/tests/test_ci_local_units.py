"""ci_local.sh go, python and web: which units each job picks, with fake toolchains first on PATH."""
import os
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "asdlc"))
import units  # noqa: E402

REAL = units.load(ROOT)
TOOLS = ("go", "gofmt", "buf", "docker", "npm", "uv", "make", "python", "ruff", "mypy", "pytest")


@pytest.fixture
def ci(tmp_path):
    log = tmp_path / "log"
    log.touch()
    for tool in TOOLS:
        fake = tmp_path / "bin" / tool
        fake.parent.mkdir(exist_ok=True)
        fake.write_text(f'#!/bin/sh\necho "$(basename "$PWD"): {tool} $*" >> "{log}"\n')
        fake.chmod(0o755)
    python = tmp_path / "bin/python3"
    python.write_text(f'#!/bin/sh\nexec "{sys.executable}" "$@"\n')
    python.chmod(0o755)

    def run(selected: str, *jobs: str, **extra: str) -> tuple[subprocess.CompletedProcess[str], str]:
        env = {**os.environ, "PATH": f"{tmp_path}/bin:{os.environ['PATH']}", "HOME": str(tmp_path), "TMPDIR": str(tmp_path),
               "DOCKER_HOST": "unix:///nowhere", "BASE": "HEAD", "UNITS": selected, **extra}
        if not extra:
            env.pop("OPENSEARCH_TEST_URL", None)
        out = subprocess.run(["bash", "tools/asdlc/ci_local.sh", *jobs], cwd=ROOT, env=env, capture_output=True, text=True)
        return out, log.read_text()

    return run


def summary(out: subprocess.CompletedProcess[str]) -> dict[str, str]:
    lines = out.stdout.split("---- summary")[1].splitlines()[1:]
    return {name: result.strip() for name, _, result in (line.partition(" ") for line in lines)}


@pytest.mark.parametrize("name", [REAL.unit("order").id, REAL.unit("order").final_id])
def test_a_go_unit_is_picked_by_its_key_and_by_its_final_id(ci, name):
    out, log = ci(name, "go")
    assert summary(out) == {"go": "PASS"}, out.stdout + out.stderr
    assert f"{Path(REAL.path('order')).name}: go test -p 2 ./..." in log
    assert log.count("go test") == 1


@pytest.mark.parametrize(("job", "name", "command"), [
    ("go", "go-sdk", "go test"),
    ("python", "modelserve", "make lint test"),
    ("python", "modelregistry", "pytest -q"),
    ("web", "admin", "npm run build"),
])
def test_each_job_runs_only_the_named_unit(ci, job, name, command):
    out, log = ci(name, job)
    assert summary(out) == {job: "PASS"}, out.stdout + out.stderr
    assert [line for line in log.splitlines() if command in line] == [
        next(line for line in log.splitlines() if line.startswith(f"{Path(REAL.path(name)).name}: {command}"))
    ]


def test_a_named_unit_that_no_selected_job_tests_fails(ci):
    out, log = ci("order", "python")
    assert out.returncode == 1
    assert summary(out) == {"python": "SKIP (no unit selected)", "order": "FAIL (no selected job tests it)"}
    assert "make" not in log and "pytest" not in log


def test_an_unknown_unit_fails(ci):
    out, _ = ci("ghost", "go")
    assert out.returncode == 1
    assert summary(out) == {"go": "FAIL", "ghost": "FAIL (no selected job tests it)"}


@pytest.mark.parametrize(("extra", "skipped"), [({}, True), ({"OPENSEARCH_TEST_URL": "http://localhost:1"}, False)])
def test_skipped_opensearch_tests_are_announced(ci, extra, skipped):
    out, _ = ci("search", "go", **extra)
    assert summary(out) == {"go": "PASS"}, out.stdout + out.stderr
    assert ("SKIP real OpenSearch tests of search" in out.stdout) is skipped


@pytest.mark.parametrize(("changed", "tested"), [("go.mod", True), ("go.sum", True), ("packages/go/pkg/x.go", True), ("package.json", False)])
def test_the_shared_go_packages_are_tested_when_the_root_module_changes(ci, tmp_path, changed, tested):
    git = tmp_path / "bin/git"
    git.write_text(f'#!/bin/sh\ncase "$1" in\n  diff) echo {changed} ;;\n  ls-files) [ "$2" = --others ] || exec {shutil.which("git")} "$@" ;;\n'
                   f'  *) exec {shutil.which("git")} "$@" ;;\nesac\n')
    git.chmod(0o755)
    out, log = ci("changed", "go")
    assert summary(out)["go"] == ("PASS" if tested else "SKIP (no unit selected)"), out.stdout + out.stderr
    assert (f"{Path(REAL.path('go-sdk')).name}: go test -p 2 ./..." in log) is tested
