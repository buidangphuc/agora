"""One root Go module (ADR-0023): the shared packages and the moved units; the other units keep their own module."""
from __future__ import annotations

import re
import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "scripts"))
import units  # noqa: E402

REAL = units.load(ROOT)
MODULE = "github.com/buidangphuc/agora"
RELEASED_SDK = f"{MODULE}/platform-core/packages/go-sdk"
SHARED = REAL.path("go-sdk")
GO_UNITS = [u for u in REAL.of_kind("go")]
IN_ROOT = [u.path for u in GO_UNITS if not (ROOT / u.path / "go.mod").exists()]
NESTED = [u.path for u in GO_UNITS if (ROOT / u.path / "go.mod").exists()]


def tracked(*patterns: str) -> list[str]:
    out = subprocess.run(["git", "ls-files", *patterns], cwd=ROOT, check=True, capture_output=True, text=True)
    return [line for line in out.stdout.splitlines() if (ROOT / line).is_file()]


def go_sources(folder: str) -> str:
    return "\n".join((ROOT / f).read_text(encoding="utf-8") for f in tracked(f"{folder}/*.go"))


def test_the_root_module_holds_the_shared_packages_without_a_module_of_their_own():
    lines = (ROOT / "go.mod").read_text(encoding="utf-8").splitlines()
    assert lines[0] == f"module {MODULE}"
    assert not [line for line in lines if line.startswith("replace") or RELEASED_SDK in line]
    assert tracked(f"{SHARED}/*go.mod", f"{SHARED}/*go.sum", "go.work") == []


@pytest.mark.parametrize("path", [SHARED, *IN_ROOT])
def test_code_of_the_root_module_uses_the_shared_packages_from_source(path):
    source = go_sources(path)
    assert RELEASED_SDK not in source
    assert f"{MODULE}/packages/go/pkg/" in source
    assert tracked(f"{path}/Dockerfile", f"{path}/buf.gen*.yaml") == ([f"{SHARED}/buf.gen.yaml"] if path == SHARED else [])


@pytest.mark.parametrize("path", NESTED)
def test_a_unit_outside_the_root_module_requires_the_released_sdk(path):
    assert re.search(rf"{re.escape(RELEASED_SDK)} v1\.2\.0\n", (ROOT / path / "go.mod").read_text(encoding="utf-8"))
    assert f"{MODULE}/packages/go" not in go_sources(path)


@pytest.mark.parametrize("path", IN_ROOT)
def test_a_unit_of_the_root_module_is_built_by_the_shared_dockerfile(path):
    services = yaml.safe_load((ROOT / units.COMPOSE).read_text(encoding="utf-8"))["services"].values()
    builds = [s["build"] for s in services if s.get("build") and (s["build"].get("args") or {}).get("UNIT") == path]
    assert builds == [{"context": ".", "dockerfile": f"{REAL.path('go-image')}/go.Dockerfile", "args": {"UNIT": path}}]
    plan = subprocess.run(["make", "-n", "docker", f"UNIT={path}"], cwd=ROOT, capture_output=True, text=True)
    assert plan.stdout.splitlines()[-1].endswith(f"-f infra/docker/go.Dockerfile --build-arg UNIT={path} .")


def test_the_shared_dockerfile_runs_as_non_root_on_an_allow_list_context():
    image = ROOT / REAL.path("go-image") / "go.Dockerfile"
    stages = image.read_text(encoding="utf-8").split("\nFROM ")
    assert "USER nonroot:nonroot" in stages[-1].splitlines()
    ignore = Path(f"{image}.dockerignore").read_text(encoding="utf-8").splitlines()
    allowed = [line[1:] for line in ignore if line.startswith("!")]
    assert ignore[0] == "*"
    assert [a for a in allowed if not (ROOT / a).exists()] == []
    assert all(any(p == a or p.startswith(f"{a}/") for a in allowed) for p in ("go.mod", "go.sum", SHARED, *IN_ROOT))
    assert {"**/.*", "**/node_modules"} <= set(ignore)


def test_a_build_without_a_unit_fails(tmp_path):
    text = (ROOT / REAL.path("go-image") / "go.Dockerfile").read_text(encoding="utf-8").replace("\\\n", " ")
    command = re.sub(r"--mount=\S+", "", re.search(r"(?m)^RUN (.*go build.*)$", text)[1]).replace("/out", str(tmp_path / "out"))
    (tmp_path / "go").write_text("#!/bin/sh\n")
    (tmp_path / "go").chmod(0o755)
    path = f"{tmp_path}:/usr/bin:/bin"
    built = subprocess.run(["sh", "-c", command], env={"PATH": path, "UNIT": "contexts/audit/audit"}, capture_output=True, text=True)
    assert built.returncode == 0, built.stderr
    refused = subprocess.run(["sh", "-c", command], env={"PATH": path}, capture_output=True, text=True)
    assert refused.returncode != 0
    assert "UNIT" in refused.stderr


def test_the_root_module_lists_no_package_of_a_unit_with_its_own_module():
    out = subprocess.run(["go", "list", "-e", "./..."], cwd=ROOT, capture_output=True, text=True, timeout=120)
    assert out.returncode == 0, out.stderr
    packages = [p.removeprefix(f"{MODULE}/") for p in out.stdout.splitlines()]
    assert f"{SHARED}/pkg/config" in packages
    allowed = (f"{SHARED}/", *(f"{p}/" for p in IN_ROOT))
    assert [p for p in packages if p != SHARED and not p.startswith(allowed)] == []


def test_one_template_generates_the_shared_stubs_from_the_contract_source():
    template = yaml.safe_load((ROOT / SHARED / "buf.gen.yaml").read_text(encoding="utf-8"))
    assert [str((ROOT / SHARED / i["directory"]).resolve()) for i in template["inputs"]] == [str(ROOT / REAL.path("proto"))]
    assert template["managed"]["override"] == [{"file_option": "go_package_prefix", "value": f"{MODULE}/{SHARED}/gen"}]
    assert {p["out"] for p in template["plugins"]} == {"gen"}
    assert tracked(f"{SHARED}/gen/*") == []
