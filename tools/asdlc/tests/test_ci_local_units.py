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
    assert f"{Path(REAL.path('order')).name}: go test -race -timeout 20m -p 2 ./..." in log
    assert log.count("go test") == 1


@pytest.mark.parametrize(("job", "name", "command"), [
    ("go", "go-sdk", "go test"),
    ("go", "contracts", "go test"),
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


@pytest.mark.parametrize("extra", [{}, {"OPENSEARCH_TEST_URL": "http://localhost:1"}])
def test_the_opensearch_tests_are_never_announced_as_skipped(ci, extra):
    out, _ = ci("search", "go", **extra)
    assert summary(out) == {"go": "PASS"}, out.stdout + out.stderr
    assert "SKIP real OpenSearch tests" not in out.stdout


def fake_change(tmp_path, changed):
    git = tmp_path / "bin/git"
    git.write_text(f'#!/bin/sh\ncase "$1" in\n  diff) echo {changed} ;;\n  ls-files) [ "$2" = --others ] || exec {shutil.which("git")} "$@" ;;\n'
                   f'  *) exec {shutil.which("git")} "$@" ;;\nesac\n')
    git.chmod(0o755)


@pytest.mark.parametrize(("changed", "tested"), [("go.mod", True), ("go.sum", True), ("packages/go/pkg/x.go", True),
                                                 ("{compose}/postgres-init/10-create-service-databases.sh", True), ("{compose}/infra.yaml", False),
                                                 ("package.json", False)])
def test_the_shared_go_packages_are_tested_when_the_root_module_changes(ci, tmp_path, changed, tested):
    fake_change(tmp_path, changed.format(compose=REAL.path("compose")))
    out, log = ci("changed", "go")
    assert summary(out)["go"] == ("PASS" if tested else "SKIP (no unit selected)"), out.stdout + out.stderr
    assert (f"{Path(REAL.path('go-sdk')).name}: go test -race -timeout 20m -p 2 ./..." in log) is tested


@pytest.mark.parametrize(("changed", "tested"), [("platform/order/v1/order.proto", True), ("internal/baseline/baseline.go", True), (None, False)])
def test_the_contract_tests_run_on_fresh_stubs_when_the_contract_changes(ci, tmp_path, changed, tested):
    contracts = REAL.path("contracts")
    fake_change(tmp_path, f"{contracts}/{changed}" if changed else "package.json")
    out, log = ci("changed", "go")
    assert summary(out)["go"] == ("PASS" if tested else "SKIP (no unit selected)"), out.stdout + out.stderr
    lines = log.splitlines()
    test, languages = f"{contracts}: go test -race -timeout 20m -p 2 ./...", f"{contracts}: buf generate --template buf.gen.languages.yaml"
    assert (test in lines) is tested
    assert not tested or lines.index(languages) < lines.index(test)


@pytest.mark.parametrize(("changed", "tested"), [
    ("{order}/internal/rpc/refusal.go", True),
    ("{gateway}/internal/edge/revocation.go", True),
    ("{recsys}/recsys/erasure.py", True),
    ("{order}/README.md", False),
    ("{order}/internal/rpc/refusal_test.go", False),
    ("{recsys}/tests/test_erasure.py", False),
    ("{buyer}/src/lib/gateway/search.ts", False),
    ("{recsys}/pyproject.toml", False),
])
def test_a_change_of_scanned_code_runs_the_contract_tests_that_scan_it(ci, tmp_path, changed, tested):
    contracts = REAL.path("contracts")
    fake_change(tmp_path, REAL.expand(changed))
    out, log = ci("changed", "go")
    assert not summary(out)["go"].startswith("FAIL"), out.stdout + out.stderr
    lines = log.splitlines()
    test = f"{contracts}: go test ."
    assert (test in lines) is tested
    assert not tested or any(line.startswith(f"{contracts}: buf generate") for line in lines[:lines.index(test)])
    assert f"{contracts}: buf generate --template buf.gen.languages.yaml" not in lines
    for scan in ("event_types_contract_test.go", "refusal_reasons_contract_test.go"):
        assert (ROOT / contracts / scan).is_file()


def test_a_failing_contract_scan_fails_the_go_job(ci, tmp_path):
    contracts = REAL.path("contracts")
    fake_change(tmp_path, REAL.expand("{order}/internal/rpc/refusal.go"))
    (tmp_path / "bin/go").write_text(f'#!/bin/sh\n[ "$(basename "$PWD")" != "{contracts}" ]\n')
    out, _ = ci("changed", "go")
    assert summary(out) == {"go": "FAIL"}, out.stdout + out.stderr
    assert "--- order: PASS" in out.stdout


@pytest.mark.parametrize(("changed", "tested"), [("{compose}/infra.yaml", True), ("{compose}/services.yaml", False)])
def test_the_store_images_run_the_registry_tests_that_read_them(ci, tmp_path, changed, tested):
    fake_change(tmp_path, REAL.expand(changed))
    out, log = ci("changed", "python")
    assert (f"{Path(REAL.path('modelregistry')).name}: pytest -q" in log.splitlines()) is tested, out.stdout + out.stderr


@pytest.mark.parametrize(("job", "changed", "tested"), [
    ("go", "{order}/README.md", False),
    ("go", "packages/go/CHANGELOG.md", False),
    ("python", "{ai}/docs/agents/architecture.md", False),
    ("web", "{web}/AGENTS.md", False),
    ("go", "{order}/FEATURES.yaml", False),
    ("go", "contracts/FEATURES.yaml", False),
    ("python", "{ai}/FEATURES.yaml", False),
    ("web", "{buyer}/FEATURES.yaml", False),
    ("go", "{order}/FEATURES.yaml {order}/main.go", True),
    ("go", "{order}/README.md {order}/main.go", True),
    ("web", "{buyer}/content/legal/quy-che-hoat-dong.md", True),
    ("python", "{langfuse-setup}/evaluators/relevance.md", True),
])
def test_only_a_doc_or_manifest_change_selects_no_unit(ci, tmp_path, job, changed, tested):
    paths = {name: REAL.path(name) for name in ("order", "ai", "web", "buyer", "langfuse-setup")}
    fake_change(tmp_path, f"-e '{changed.format(**paths)}' | tr ' ' '\\n'")
    out, _ = ci("changed", job)
    assert summary(out)[job] == ("PASS" if tested else "SKIP (no unit selected)"), out.stdout + out.stderr


def test_the_real_redis_tests_get_a_throwaway_container(ci):
    out, log = ci("ai", "python", REAL_REDIS_URL="")
    assert summary(out) == {"python": "PASS"}, out.stdout + out.stderr
    lines = [line.partition(": ")[2] for line in log.splitlines()]
    started = next(i for i, line in enumerate(lines) if line.startswith("docker run -d --rm -p 127.0.0.1::6379 redis:"))
    tested = next(i for i, line in enumerate(lines) if "tests.plugins.real_redis" in line)
    assert started < tested < next(i for i, line in enumerate(lines) if line.startswith("docker stop"))


def test_a_redis_that_never_answers_fails_the_unit_and_does_not_hang(ci, tmp_path):
    (tmp_path / "bin/docker").write_text('#!/bin/sh\n[ "$1" != exec ]\n')
    (tmp_path / "bin/sleep").write_text("#!/bin/sh\n")
    (tmp_path / "bin/sleep").chmod(0o755)
    out, log = ci("ai", "python", REAL_REDIS_URL="")
    assert summary(out) == {"python": "FAIL"}, out.stdout + out.stderr
    assert "the throwaway Redis did not answer after 50 pings" in out.stdout
    assert "tests.plugins.real_redis" not in log


def test_a_given_redis_is_used_as_it_is(ci):
    out, log = ci("ai", "python", REAL_REDIS_URL="redis://localhost:1/15")
    assert summary(out) == {"python": "PASS"}, out.stdout + out.stderr
    assert "tests.plugins.real_redis" in log and "docker run" not in log


def test_the_ai_gate_runs_the_eval_recipe_with_the_example_settings(ci):
    out, log = ci("ai", "python", REAL_REDIS_URL="redis://localhost:1/15")
    assert summary(out) == {"python": "PASS"}, out.stdout + out.stderr
    assert f"{Path(REAL.path('ai')).name}: make eval UV_RUN=uv run --env-file .env.example --all-extras" in log.splitlines()
    assert "--min-score" not in log


def test_mutation_is_advisory_and_not_a_default_job(ci):
    out, log = ci("order", "mutation")
    assert summary(out) == {"mutation": "PASS"}, out.stdout + out.stderr
    assert f"{Path(REAL.path('order')).name}: go run github.com/go-gremlins/gremlins" in log
    default = next(line for line in (ROOT / "tools/asdlc/ci_local.sh").read_text().splitlines() if "-eq 0 ] && JOBS=(" in line)
    assert "mutation" not in default and "security-review" not in default
